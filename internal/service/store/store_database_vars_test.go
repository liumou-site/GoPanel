package service

import (
	"strings"
	"testing"
)

// store_database_vars_test.go 商店关联数据库的凭据生成与库名回退。
// TestRandomStoreDBUser 随机用户名生成：前缀取 ident、后缀随机、命中取值规则
func TestRandomStoreDBUser(t *testing.T) {
	user, err := randomStoreDBUser(`WordPress-Super.Blog`)
	if err != nil {
		t.Fatalf("生成随机用户名失败: %v", err)
	}
	if !strings.HasPrefix(user, `wordpres`) || !storeDBUserPattern.MatchString(user) {
		t.Errorf("随机用户名格式不符合预期: %q", user)
	}
	// ident 全部为非法字符时回退 app 前缀
	user2, err := randomStoreDBUser(`中文!!`)
	if err != nil {
		t.Fatalf("生成随机用户名失败: %v", err)
	}
	if !strings.HasPrefix(user2, `app_`) || !storeDBUserPattern.MatchString(user2) {
		t.Errorf("非法 ident 应回退 app 前缀: %q", user2)
	}
	a, err := randomStoreSecret(16)
	if err != nil || len(a) != 16 {
		t.Fatalf("随机密码长度应为 16，实际 %q err=%v", a, err)
	}
	if strings.Compare(a, mustRandom(t, 16)) == 0 {
		t.Error("两次随机生成不应相同")
	}
}

// mustRandom 测试辅助：失败即终止
func mustRandom(t *testing.T, n int) string {
	t.Helper()
	value, err := randomStoreSecret(n)
	if err != nil {
		t.Fatalf("生成随机串失败: %v", err)
	}
	return value
}

// TestParseStoreAppDatabaseExtendedTypes 扩展类型：postgresql / redis / valkey 合法（声明值保留原文）
func TestParseStoreAppDatabaseExtendedTypes(t *testing.T) {
	for _, typ := range []string{`postgresql`, `redis`, `valkey`} {
		spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"
compose = "services: {}\n"

[database]
types = ["` + typ + `"]
required = true
`))
		if err != nil {
			t.Fatalf("types=%s 应解析通过: %v", typ, err)
		}
		if len(spec.Databases[0].Types) != 1 || strings.Compare(spec.Databases[0].Types[0], typ) != 0 {
			t.Errorf("types=%s 应原样保留，实际 %v", typ, spec.Databases[0].Types)
		}
	}
}

// TestBuildStoreDatabaseVarsSkipsEmptySlots 值为空的槽位不注入：
// Redis/valkey 关联没有库与账号概念，name / user（及免密实例的 password）为空
func TestBuildStoreDatabaseVarsSkipsEmptySlots(t *testing.T) {
	vars := buildStoreDatabaseVars(nil, map[string]string{
		`host`: `127.0.0.1`, `port`: `6379`, `name`: ``, `user`: ``, `password`: ``,
	})
	if len(vars) != 2 || strings.Compare(vars[`DB_HOST`], `127.0.0.1`) != 0 || strings.Compare(vars[`DB_PORT`], `6379`) != 0 {
		t.Errorf("空值槽位不应注入变量，实际 %v", vars)
	}
	// SQL 类库五槽均有值，全部注入
	full := buildStoreDatabaseVars(nil, map[string]string{
		`host`: `127.0.0.1`, `port`: `3306`, `name`: `blog`, `user`: `blog_u`, `password`: `p1`,
	})
	if len(full) != 5 {
		t.Errorf("五槽有值时应全部注入，实际 %v", full)
	}
}

// TestParseStoreAppDatabaseNameFallback 连字符标识的库名回退：
// Redis 组不使用库名（ident 含连字符不应导致解析失败）；
// SQL 组未声明 name 时回退 ident 并把非法字符替换为下划线
func TestParseStoreAppDatabaseNameFallback(t *testing.T) {
	// 形态同 ipam-go：SQL 组有 name，Redis 组无 name，ident 含连字符
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "ipam-go"
compose = "services: {}\n"

[[databases]]
types = ["mysql", "mariadb"]
name = "ipam"
required = true

[[databases]]
types = ["redis", "valkey"]
required = false

[databases.env]
host = "CACHE_HOST"
port = "CACHE_PORT"
password = "CACHE_PASSWORD"
`))
	if err != nil {
		t.Fatalf("Redis 组不应因 ident 连字符解析失败: %v", err)
	}
	if strings.Compare(spec.Databases[1].Name, ``) != 0 {
		t.Errorf("Redis 组库名应为空（不使用），实际 %q", spec.Databases[1].Name)
	}
	// SQL 组未声明 name：回退 ident 并合法化（连字符 → 下划线）
	spec2, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "my-app"

[database]
types = ["postgresql"]
required = true
`))
	if err != nil {
		t.Fatalf("SQL 组库名回退应解析通过: %v", err)
	}
	if strings.Compare(spec2.Databases[0].Name, `my_app`) != 0 {
		t.Errorf("SQL 组库名应合法化为 my_app，实际 %q", spec2.Databases[0].Name)
	}
	// Redis-only 组显式声明非法 name 同样不校验（库名不参与 Redis 关联）
	if _, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "app1"

[database]
types = ["redis"]
name = "bad-name!"
required = true
`)); err != nil {
		t.Fatalf("Redis 组显式 name 不应校验: %v", err)
	}
}
