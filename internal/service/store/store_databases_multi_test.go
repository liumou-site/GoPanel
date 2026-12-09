package service

import (
	"strings"
	"testing"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// [[databases]] 多组关联声明 + 本机实例 host.docker.internal 连通性保障。

// multiDbSpecTOML 同时关联 PostgreSQL 与 Redis 的应用描述（JumpServer 形态）
const multiDbSpecTOML = `
schema = "gopanel.store/v1"
ident = "bastion"
name = "Bastion"
version = "1.0.0"
category = "安全"
compose = "services:\n  bastion:\n    image: bastion:latest\n    environment:\n      DB_HOST: \"${DB_HOST}\"\n      DB_NAME: \"${DB_NAME}\"\n      REDIS_HOST: \"${REDIS_HOST}\"\n      REDIS_PORT: \"${REDIS_PORT}\"\n"

[[databases]]
types = ["postgresql"]
name = "bastion_db"
required = true

[[databases]]
types = ["redis", "valkey"]
required = true

[databases.env]
host = "REDIS_HOST"
port = "REDIS_PORT"
password = "REDIS_PASSWORD"
`

// TestParseStoreAppDatabasesMultiGroup 解析 [[databases]] 多组声明
func TestParseStoreAppDatabasesMultiGroup(t *testing.T) {
	spec, err := ParseStoreApp([]byte(multiDbSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Databases) != 2 {
		t.Fatalf("应解析出 2 组数据库声明，实际 %d", len(spec.Databases))
	}
	pg, redis := spec.Databases[0], spec.Databases[1]
	if len(pg.Types) != 1 || strings.Compare(pg.Types[0], `postgresql`) != 0 || !pg.Required || strings.Compare(pg.Name, `bastion_db`) != 0 {
		t.Errorf("第 1 组应为 required postgresql / 库名 bastion_db，实际 %+v", pg)
	}
	if len(redis.Types) != 2 || strings.Compare(redis.Types[0], `redis`) != 0 || strings.Compare(redis.Types[1], `valkey`) != 0 || !redis.Required {
		t.Errorf("第 2 组应为 required redis+valkey，实际 %+v", redis)
	}
	// 第 2 组绑定的变量名应生效
	if strings.Compare(redis.Env.Host, `REDIS_HOST`) != 0 || strings.Compare(redis.Env.Port, `REDIS_PORT`) != 0 || strings.Compare(redis.Env.Password, `REDIS_PASSWORD`) != 0 {
		t.Errorf("第 2 组的 REDIS_* 绑定应生效，实际 %+v", redis.Env)
	}
}

// TestParseStoreAppDatabasesExclusive 单组与多组写法不允许同时声明
func TestParseStoreAppDatabasesExclusive(t *testing.T) {
	_, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
types = ["mysql"]

[[databases]]
types = ["redis"]
`))
	if err == nil {
		t.Fatal("[database] 与 [[databases]] 同时声明应报错")
	}
}

// TestParseStoreAppDatabasesVarConflict 多组注入变量名冲突必须被拒绝：
// SQL 组默认 DB_*，Redis 组未绑定 env 时 host/port/password 槽位同样回退 DB_*
func TestParseStoreAppDatabasesVarConflict(t *testing.T) {
	_, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[[databases]]
types = ["postgresql"]

[[databases]]
types = ["redis"]
`))
	if err == nil {
		t.Fatal("SQL 组与 Redis 组均回退 DB_* 默认名时应报冲突")
	}
	if !strings.Contains(err.Error(), `冲突`) {
		t.Errorf("错误信息应指出变量名冲突，实际 %v", err)
	}
}

// TestBuildStoreDatabaseVarsMultiGroup 多组各自绑定变量名，互不覆盖
func TestBuildStoreDatabaseVarsMultiGroup(t *testing.T) {
	spec, err := ParseStoreApp([]byte(multiDbSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	pgVars := buildStoreDatabaseVars(spec.Databases[0], map[string]string{
		`host`: `host.docker.internal`, `port`: `5432`, `name`: `bastion_db`, `user`: `bastion_u1`, `password`: `pgPassw0rd`,
	})
	if strings.Compare(pgVars[`DB_HOST`], `host.docker.internal`) != 0 || strings.Compare(pgVars[`DB_NAME`], `bastion_db`) != 0 {
		t.Errorf("PG 组应注入 DB_* 变量，实际 %v", pgVars)
	}
	redisVars := buildStoreDatabaseVars(spec.Databases[1], map[string]string{
		`host`: `host.docker.internal`, `port`: `6379`, `password`: `redisPassw0rd`,
	})
	if strings.Compare(redisVars[`REDIS_HOST`], `host.docker.internal`) != 0 || strings.Compare(redisVars[`REDIS_PORT`], `6379`) != 0 || strings.Compare(redisVars[`REDIS_PASSWORD`], `redisPassw0rd`) != 0 {
		t.Errorf("Redis 组应注入 REDIS_* 变量，实际 %v", redisVars)
	}
	if len(redisVars) != 3 {
		t.Errorf("Redis 组不应注入 name / user 槽位，实际 %v", redisVars)
	}
}

// TestResolveStoreDatabasesRequiredMulti required 多组缺少任一关联即报错
func TestResolveStoreDatabasesRequiredMulti(t *testing.T) {
	spec, err := ParseStoreApp([]byte(multiDbSpecTOML))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	// 两组均未提交
	if _, err := (&StoreService{}).resolveStoreDatabases(spec, nil); err == nil {
		t.Fatal("required 多组均未关联应报错")
	}
	// 只提交第 0 组：第 1 组 required 未关联应报错（组下标匹配）
	res, err := (&StoreService{}).resolveStoreDatabases(spec, []StoreApplyDatabase{{Index: 0, InstanceUuid: "0192d3e4-0000-7000-8000-000000000001"}})
	if err == nil {
		t.Fatalf("第 1 组 required 未关联应报错，实际 %v", res)
	}
}

// TestEnsureStoreExtraHosts 编排文件补写 host-gateway 映射：
// 未声明的服务追加、列表形态合并、已声明的服务跳过、全部声明时原样返回
func TestEnsureStoreExtraHosts(t *testing.T) {
	in := `services:
  a:
    image: a:latest
  b:
    image: b:latest
    extra_hosts:
      - "host.docker.internal:host-gateway"
  c:
    image: c:latest
    extra_hosts:
      other: 1.2.3.4
`
	out, err := ensureStoreExtraHosts(in)
	if err != nil {
		t.Fatalf("补写 extra_hosts 失败: %v", err)
	}
	for _, want := range []string{
		`a:`, `b:`, `c:`,
		`host.docker.internal:host-gateway`,
		`other: 1.2.3.4`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("补写结果缺少 %q:\n%s", want, out)
		}
	}
	if strings.Count(out, `host.docker.internal`) < 3 || strings.Count(out, `host-gateway`) < 3 {
		t.Errorf("三个服务都应有 host-gateway 映射:\n%s", out)
	}
	// 已全部声明：原样返回
	same, err := ensureStoreExtraHosts(out)
	if err != nil {
		t.Fatalf("二次补写失败: %v", err)
	}
	if strings.Compare(same, out) != 0 {
		t.Error("全部服务已声明映射时应原样返回")
	}
	// 非 YAML 内容：报错由调用方降级为警告
	if _, err := ensureStoreExtraHosts("not: [valid: yaml"); err == nil {
		t.Error("YAML 解析失败应返回错误")
	}
}

// TestStoreInstanceHost 实例连接地址：本机容器与宿主机注入 host.docker.internal，远程取配置地址
func TestStoreInstanceHost(t *testing.T) {
	if host := storeInstanceHost(&databasemodel.Database{From: `local`}); strings.Compare(host, `host.docker.internal`) != 0 {
		t.Errorf("本机容器实例应注入 host.docker.internal，实际 %q", host)
	}
	if host := storeInstanceHost(&databasemodel.Database{From: `host`, Address: `127.0.0.1`}); strings.Compare(host, `host.docker.internal`) != 0 {
		t.Errorf("宿主机实例应注入 host.docker.internal，实际 %q", host)
	}
	if host := storeInstanceHost(&databasemodel.Database{From: `remote`, Address: `10.0.0.8`}); strings.Compare(host, `10.0.0.8`) != 0 {
		t.Errorf("远程实例应取配置地址，实际 %q", host)
	}
}
