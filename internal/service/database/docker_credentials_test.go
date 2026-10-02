package database

import (
	"path/filepath"
	"testing"

	"github.com/moby/moby/api/types/container"
)

// docker_credentials_test.go 容器凭据解析（环境变量 / 启动参数 / 1Panel .env）。
// 全部为纯函数测试，不触碰 Docker 环境。

func TestCredFromEnv(t *testing.T) {
	// MySQL：root 密码变量
	got := credFromEnv(`mysql`, map[string]string{`mysql_root_password`: `p@ss1`})
	if got.Username != `root` || got.Password != `p@ss1` {
		t.Fatalf("mysql env 解析不符: %+v", got)
	}
	// MariaDB：专用变量名
	got = credFromEnv(`mariadb`, map[string]string{`mariadb_root_password`: `mp`})
	if got.Username != `root` || got.Password != `mp` {
		t.Fatalf("mariadb env 解析不符: %+v", got)
	}
	// MySQL 普通用户（无 root 变量）
	got = credFromEnv(`mysql`, map[string]string{
		`mysql_user`: `app`, `mysql_password`: `app123`,
	})
	if got.Username != `app` || got.Password != `app123` {
		t.Fatalf("mysql 普通用户解析不符: %+v", got)
	}
	// PostgreSQL：用户缺省 postgres + 初始库
	got = credFromEnv(`postgresql`, map[string]string{
		`postgres_password`: `pgp`, `postgres_db`: `initdb`,
	})
	if got.Username != `postgres` || got.Password != `pgp` || got.InitialDB != `initdb` {
		t.Fatalf("postgresql env 解析不符: %+v", got)
	}
	// MongoDB：初始库固定 admin
	got = credFromEnv(`mongodb`, map[string]string{
		`mongo_initdb_root_username`: `mongoroot`,
		`mongo_initdb_root_password`: `mongop`,
	})
	if got.Username != `mongoroot` || got.Password != `mongop` || got.InitialDB != `admin` {
		t.Fatalf("mongodb env 解析不符: %+v", got)
	}
	// Redis：REDIS_PASSWORD
	got = credFromEnv(`redis`, map[string]string{`redis_password`: `redp`})
	if got.Password != `redp` {
		t.Fatalf("redis env 解析不符: %+v", got)
	}
}

func TestCredFromArgsRedis(t *testing.T) {
	// --requirepass xxx 形式
	got := credFromArgs(`redis`, []string{`redis-server`, `--requirepass`, `abc`})
	if got.Password != `abc` {
		t.Fatalf("redis requirepass 参数解析不符: %+v", got)
	}
	// --requirepass=xxx 形式
	got = credFromArgs(`redis`, []string{`redis-server`, `--requirepass=xyz`})
	if got.Password != `xyz` {
		t.Fatalf("redis requirepass= 解析不符: %+v", got)
	}
	// 非 redis 类型不取
	if got := credFromArgs(`mysql`, []string{`--requirepass`, `x`}); got.Password != `` {
		t.Fatalf("非 redis 不应解析: %+v", got)
	}
}

func TestParseEnvFile(t *testing.T) {
	content := `
# 注释行
root_password="quoted@123"
username='single'
export exported_key=val1
plain= plainv
`
	m := parseEnvFile(content)
	if m[`root_password`] != `quoted@123` {
		t.Fatalf("双引号未剥离: %q", m[`root_password`])
	}
	if m[`username`] != `single` {
		t.Fatalf("单引号未剥离: %q", m[`username`])
	}
	if m[`exported_key`] != `val1` {
		t.Fatalf("export 前缀未处理: %q", m[`exported_key`])
	}
	if m[`plain`] != `plainv` {
		t.Fatalf("值两侧空白未处理: %q", m[`plain`])
	}
}

func TestCredFromPanelEnvContent(t *testing.T) {
	// 1Panel MySQL .env
	got := credFromPanelEnvContent(`mysql`, `root_password=mysqlroot`)
	if got.Username != `root` || got.Password != `mysqlroot` {
		t.Fatalf("1panel mysql .env 解析不符: %+v", got)
	}
	// 1Panel PostgreSQL .env
	got = credFromPanelEnvContent(`postgresql`, "username=pguser\npassword=pgpass")
	if got.Username != `pguser` || got.Password != `pgpass` {
		t.Fatalf("1panel postgresql .env 解析不符: %+v", got)
	}
	// 1Panel Redis .env
	got = credFromPanelEnvContent(`redis`, `password=redispass`)
	if got.Password != `redispass` {
		t.Fatalf("1panel redis .env 解析不符: %+v", got)
	}
	// 1Panel MongoDB .env：username 缺省 root
	got = credFromPanelEnvContent(`mongodb`, `root_password=mongoroot`)
	if got.Username != `root` || got.Password != `mongoroot` || got.InitialDB != `admin` {
		t.Fatalf("1panel mongodb .env 解析不符: %+v", got)
	}
}

func TestPanelEnvCandidatePaths(t *testing.T) {
	mounts := []container.MountPoint{
		{Type: `bind`, Source: `/opt/1panel/apps/mysql/mysql/conf`, Destination: `/etc/mysql/conf.d`},
		{Type: `bind`, Source: `/opt/1panel/apps/mysql/mysql/data`, Destination: `/var/lib/mysql`},
		// 非 bind 挂载忽略
		{Type: `volume`, Source: `/var/lib/docker/volumes/x/_data`, Destination: `/x`},
	}
	paths := panelEnvCandidatePaths(mounts)
	// 应用目录 .env（/opt/1panel/apps/mysql/mysql/.env）必须出现
	want := filepath.Clean(`/opt/1panel/apps/mysql/mysql/.env`)
	found := false
	for _, p := range paths {
		if p == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("候选路径未包含 %q，实际 %v", want, paths)
	}
	// 路径去重
	seen := map[string]int{}
	for _, p := range paths {
		seen[p]++
		if seen[p] > 1 {
			t.Fatalf("候选路径重复: %q", p)
		}
	}
}

// TestCredentialsFromContainerPrecedence 环境变量优先于 .env（优先级用户口径）。
func TestCredentialsFromContainerPrecedence(t *testing.T) {
	// 环境变量已有密码 → 直接生效，不读 .env
	c := container.InspectResponse{
		Config: &container.Config{
			Env: []string{`MYSQL_ROOT_PASSWORD=envpass`},
		},
		Mounts: []container.MountPoint{
			{Type: `bind`, Source: `/opt/1panel/apps/mysql/mysql/conf`},
		},
	}
	got := credentialsFromContainer(`mysql`, c)
	if got.Username != `root` || got.Password != `envpass` {
		t.Fatalf("环境变量密码应优先: %+v", got)
	}
}

// TestCredentialsFromContainerMerge 环境变量缺密码时，
// 启动参数 / .env 仅补空字段（不覆盖已有账号）。
func TestCredentialsFromContainerMerge(t *testing.T) {
	// Redis 无环境变量密码 → 启动参数 --requirepass 兜底
	c := container.InspectResponse{
		Config: &container.Config{
			Env: []string{`REDIS_PASSWORD=`},
			Cmd: []string{`redis-server`, `--requirepass`, `argpass`},
		},
	}
	got := credentialsFromContainer(`redis`, c)
	if got.Password != `argpass` {
		t.Fatalf("启动参数应兜底密码: %+v", got)
	}
}
