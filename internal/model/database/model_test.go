package database

import (
	"strings"
	"testing"
)

func TestValidFrom(t *testing.T) {
	for _, v := range []string{FromLocal, FromHost, FromRemote, "", " HOST ", "Local"} {
		if !ValidFrom(v) {
			t.Errorf("ValidFrom(%q) 应为 true", v)
		}
	}
	for _, v := range []string{"unknown", "docker"} {
		if ValidFrom(v) {
			t.Errorf("ValidFrom(%q) 应为 false", v)
		}
	}
}

func TestValidType(t *testing.T) {
	for _, v := range []string{TypeMySQL, TypeMariaDB, TypePostgresql, TypeRedis, TypeValkey, TypeMongodb, "MYSQL"} {
		if !ValidType(v) {
			t.Errorf("ValidType(%q) 应为 true（大小写不敏感）", v)
		}
	}
	for _, v := range []string{"", " mysql ", "sqlite"} {
		if ValidType(v) {
			t.Errorf("ValidType(%q) 应为 false（不 Trim）", v)
		}
	}
}

func TestNormalizeType(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{TypeMariaDB, TypeMySQL},
		{TypeValkey, TypeRedis},
		{TypePostgresql, TypePostgresql},
		{TypeRedis, TypeRedis},
		{TypeMongodb, TypeMongodb},
		{"unknown", TypeMySQL},
		{"", TypeMySQL},
	}
	for _, tc := range cases {
		if got := NormalizeType(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("NormalizeType(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestDatabaseApplyDefaults(t *testing.T) {
	m := &Database{Name: "  db1  ", Type: " MariaDB ", From: " HOST ", Address: "  "}
	m.ApplyDefaults()
	if strings.Compare(m.Name, "db1") != 0 || strings.Compare(m.Type, TypeMariaDB) != 0 || strings.Compare(m.From, FromHost) != 0 {
		t.Fatalf("归一化结果 = %+v", m)
	}
	if strings.Compare(m.Address, "127.0.0.1") != 0 {
		t.Fatalf("host 来源且地址为空应回落 127.0.0.1，实际 %q", m.Address)
	}
	if m.Timeout != 30 {
		t.Fatalf("Timeout = %d，期望 30", m.Timeout)
	}

	empty := &Database{}
	empty.ApplyDefaults()
	if strings.Compare(empty.From, FromRemote) != 0 {
		t.Fatalf("From 为空应回落 remote，实际 %q", empty.From)
	}
}

func TestDatabaseTableName(t *testing.T) {
	if got := (Database{}).TableName(); strings.Compare(got, "db_database") != 0 {
		t.Fatalf("TableName = %q", got)
	}
}
