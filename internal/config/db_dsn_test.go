package config

import (
	"strings"
	"testing"
)

func TestEndpoint(t *testing.T) {
	cases := []struct {
		name string
		db   DB
		want string
	}{
		{"host 带端口时以 host 为准", DB{Type: "mysql", Host: "127.0.0.1:3307", Port: 3306}, "127.0.0.1:3307"},
		{"host 未带端口时用 DB_PORT", DB{Type: "mysql", Host: "db.local", Port: 3307}, "db.local:3307"},
		{"主机为空且指定 DB_PORT 时补回环地址", DB{Type: "postgres", Port: 5433}, "127.0.0.1:5433"},
		{"host 为空且未指定端口时返回空", DB{Type: "postgres"}, ""},
		{"IPv6 写法", DB{Type: "postgres", Host: "[::1]:5433"}, "[::1]:5433"},
	}
	for _, c := range cases {
		if got := c.db.Endpoint(); strings.Compare(got, c.want) != 0 {
			t.Errorf("%s: Endpoint() = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestEndpointWithDefault(t *testing.T) {
	cases := []struct {
		name string
		db   DB
		want string
	}{
		{"mysql 默认端口", DB{Type: "mysql", Host: "db.local"}, "db.local:3306"},
		{"postgres 默认端口", DB{Type: "postgres", Host: "db.local"}, "db.local:5432"},
		{"DB_PORT 覆盖默认端口", DB{Type: "mysql", Host: "db.local", Port: 3307}, "db.local:3307"},
		{"host 已带端口不被覆盖", DB{Type: "mysql", Host: "db.local:3308", Port: 3307}, "db.local:3308"},
		{"sqlite 无网络端口", DB{Type: "sqlite", Host: ""}, ""},
	}
	for _, c := range cases {
		if got := c.db.EndpointWithDefault(); strings.Compare(got, c.want) != 0 {
			t.Errorf("%s: EndpointWithDefault() = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDSNUsesPort(t *testing.T) {
	mysql := DB{Type: "mysql", User: "u", Password: "p", Host: "h", Port: 3307, Database: "d"}.DSN()
	if strings.Compare(mysql, "u:p@tcp(h:3307)/d?charset=utf8mb4&parseTime=true&loc=Local") != 0 {
		t.Fatalf("mysql DSN 未使用 GOPANEL_DB_PORT: %q", mysql)
	}
	pg := DB{Type: "postgres", User: "u", Password: "p", Host: "h", Port: 5433, Database: "d"}.DSN()
	if strings.Compare(pg, "host=h port=5433 user=u password=p dbname=d sslmode=disable") != 0 {
		t.Fatalf("postgres DSN 未使用 GOPANEL_DB_PORT: %q", pg)
	}
	// host 自带端口时以 host 为准，并拆成独立的 host= 与 port= 字段
	pgHostPort := DB{Type: "postgres", User: "u", Password: "p", Host: "db.local:5434", Port: 5433, Database: "d"}.DSN()
	if strings.Compare(pgHostPort, "host=db.local port=5434 user=u password=p dbname=d sslmode=disable") != 0 {
		t.Fatalf("postgres DSN 未拆分 host 自带端口: %q", pgHostPort)
	}
	// IPv6 字面量去掉方括号后放入 host 字段
	pgV6 := DB{Type: "postgres", User: "u", Password: "p", Host: "[::1]:5433", Database: "d"}.DSN()
	if strings.Compare(pgV6, "host=::1 port=5433 user=u password=p dbname=d sslmode=disable") != 0 {
		t.Fatalf("postgres IPv6 DSN = %q", pgV6)
	}
	if got := (DB{Type: "sqlite", Database: "gopanel.db"}).DSN(); strings.Compare(got, "gopanel.db") != 0 {
		t.Fatalf("sqlite DSN = %q", got)
	}
}
