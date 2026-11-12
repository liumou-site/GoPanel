package database

import "testing"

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
		if got := NormalizeType(tc.in); got != tc.want {
			t.Errorf("NormalizeType(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestDatabaseApplyDefaults(t *testing.T) {
	m := &Database{Name: "  db1  ", Type: " MariaDB ", From: " HOST ", Address: "  "}
	m.ApplyDefaults()
	if m.Name != "db1" || m.Type != TypeMariaDB || m.From != FromHost {
		t.Fatalf("归一化结果 = %+v", m)
	}
	if m.Address != "127.0.0.1" {
		t.Fatalf("host 来源且地址为空应回落 127.0.0.1，实际 %q", m.Address)
	}
	if m.Timeout != 30 {
		t.Fatalf("Timeout = %d，期望 30", m.Timeout)
	}

	empty := &Database{}
	empty.ApplyDefaults()
	if empty.From != FromRemote {
		t.Fatalf("From 为空应回落 remote，实际 %q", empty.From)
	}
}

func TestDatabaseTableName(t *testing.T) {
	if got := (Database{}).TableName(); got != "db_database" {
		t.Fatalf("TableName = %q", got)
	}
}
