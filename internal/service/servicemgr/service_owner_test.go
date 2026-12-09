package servicemgr

import (
	"strings"
	"testing"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// entryOf 取清单条目（不存在时终止测试）
func entryOf(t *testing.T, name string) *servicemgrdata.Entry {
	t.Helper()
	entry := findEntry(name)
	if entry == nil {
		t.Fatalf("清单里没有 %s", name)
	}
	return entry
}

// TestOwnerByPrimaryUnit unit 归属：软链解析后的真实 unit 名决定归属。
//
// 回归点：Debian 系 mysql.service 是 mariadb.service 的软链、两者共用一套
// mysqld/mariadbd，此前 mysql 与 mariadb 会同时判为「已安装运行中」，
// 同一个数据库在纳管列表里出现两行。
func TestOwnerByPrimaryUnit(t *testing.T) {
	cases := []struct {
		name     string
		unitFile string
		current  string
		want     string
	}{
		{"MariaDB 主机的 mysql 条目让位给 mariadb", `mariadb.service`, `mysql`, `mariadb`},
		{"MariaDB 主机的 mariadb 条目归自己", `mariadb.service`, `mariadb`, `mariadb`},
		{"真 MySQL 主机的 mariadb 条目让位给 mysql", `mysql.service`, `mariadb`, `mysql`},
		{"真 MySQL 主机的 mysql 条目归自己", `mysql.service`, `mysql`, `mysql`},
		// mysqld.service 是 mysql 条目的次选 unit（非任何条目的主 unit）：无更匹配者则归当前条目
		{"非主 unit 归当前条目", `mysqld.service`, `mysql`, `mysql`},
	}
	for _, c := range cases {
		got := ownerByPrimaryUnit(c.unitFile, entryOf(t, c.current))
		if strings.Compare(got, c.want) != 0 {
			t.Errorf("%s：ownerByPrimaryUnit(%q, %s) = %q，期望 %q",
				c.name, c.unitFile, c.current, got, c.want)
		}
	}
}

// TestOwnerByPrimaryBinary 无 unit 时按真实二进制名归属（同样覆盖软链场景：
// Debian 下 /usr/sbin/mysqld 解析后就是 mariadbd）
func TestOwnerByPrimaryBinary(t *testing.T) {
	cases := []struct {
		name    string
		binary  string
		current string
		want    string
	}{
		{"mariadbd 归 mariadb（mysql 条目不冒领）", `mariadbd`, `mysql`, `mariadb`},
		{"mariadbd 归 mariadb", `mariadbd`, `mariadb`, `mariadb`},
		{"mysqld 归 mysql", `mysqld`, `mysql`, `mysql`},
		{"mysqld 归 mysql（mariadb 条目不冒领）", `mysqld`, `mariadb`, `mysql`},
		{"valkey-server 归 valkey（redis 条目不冒领）", `valkey-server`, `redis`, `valkey`},
		{"redis-server 归 redis", `redis-server`, `redis`, `redis`},
		{"未知二进制归当前条目", `unknown-daemon`, `mysql`, `mysql`},
	}
	for _, c := range cases {
		got := ownerByPrimaryBinary(c.binary, entryOf(t, c.current))
		if strings.Compare(got, c.want) != 0 {
			t.Errorf("%s：ownerByPrimaryBinary(%q, %s) = %q，期望 %q",
				c.name, c.binary, c.current, got, c.want)
		}
	}
}

// TestOwnerByImage 容器实例归属：镜像名决定归属（Valkey 容器不归 Redis）
func TestOwnerByImage(t *testing.T) {
	cases := []struct {
		name    string
		image   string
		current string
		want    string
	}{
		{"valkey 镜像归 valkey", `valkey/valkey:8.0`, `redis`, `valkey`},
		{"带仓库前缀的 valkey 镜像", `docker.io/bitnami/valkey:8.0`, `redis`, `valkey`},
		{"redis 镜像归 redis", `redis:7-alpine`, `redis`, `redis`},
		{"mariadb 镜像归 mariadb", `mariadb:11.8`, `mysql`, `mariadb`},
		{"无匹配镜像归当前条目", `unknown/db:1`, `mysql`, `mysql`},
		{"valkey 容器对 valkey 条目仍归自己", `valkey/valkey:8.0`, `valkey`, `valkey`},
	}
	for _, c := range cases {
		got := ownerByImage(c.image, entryOf(t, c.current))
		if strings.Compare(got, c.want) != 0 {
			t.Errorf("%s：ownerByImage(%q, %s) = %q，期望 %q",
				c.name, c.image, c.current, got, c.want)
		}
	}
}
