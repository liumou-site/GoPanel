package database

import (
	"strings"
	"testing"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

func TestNormalizeQuickDBType(t *testing.T) {
	cases := []struct {
		in   string
		want string
		bad  bool
	}{
		{`mysql`, database.TypeMySQL, false},
		{`MariaDB`, database.TypeMySQL, false},
		{`postgresql`, database.TypePostgresql, false},
		{`valkey`, database.TypeRedis, false},
		{`redis`, database.TypeRedis, false},
		{`mongodb`, database.TypeMongodb, false},
		{`  `, ``, false},
		{`oracle`, ``, true},
	}
	for _, c := range cases {
		got, err := normalizeQuickDBType(c.in)
		if (err != nil) != c.bad {
			t.Errorf("%q：err = %v，期望 bad=%v", c.in, err, c.bad)
			continue
		}
		if strings.Compare(got, c.want) != 0 {
			t.Errorf("%q：得到 %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestBuiltinQuickCommands(t *testing.T) {
	all := builtinViews(``)
	if len(all) != 16 {
		t.Fatalf("四种类型各 4 条预设，实际 %d", len(all))
	}
	for _, v := range all {
		if !v.Builtin || !isBuiltinQuickCommand(v.Uuid) || strings.Compare(v.Command, ``) == 0 || strings.Compare(v.DBType, ``) == 0 {
			t.Fatalf("内置预设字段不完整: %+v", v)
		}
	}
	mysqlOnly := builtinViews(database.TypeMySQL)
	if len(mysqlOnly) != 4 || strings.Compare(mysqlOnly[0].DBType, database.TypeMySQL) != 0 {
		t.Fatalf("按类型过滤不符，实际 %v", mysqlOnly)
	}
}

func TestValidateQuickCommand(t *testing.T) {
	cases := []struct {
		name, command string
		bad           bool
	}{
		{`列出库`, `SHOW DATABASES;`, false},
		{`  `, `SELECT 1`, true},
		{`x`, ``, true},
		{strings.Repeat(`a`, 101), `x`, true},
		{`x`, strings.Repeat(`a`, 2001), true},
		{`x`, "SELECT\x00 1", true},
	}
	for _, c := range cases {
		err := validateQuickCommand(c.name, c.command)
		if (err != nil) != c.bad {
			t.Errorf("validate(%q,%q) = %v，期望 bad=%v", c.name, c.command, err, c.bad)
		}
	}
}

func TestBuiltinQuickCommandsImmutable(t *testing.T) {
	// 内置/空 uuid 在访问仓储前即被拒绝，可用零值 Service 验证，无需数据库
	s := &Service{}
	if err := s.DeleteQuickCommand(`builtin-mysql-0`); err == nil {
		t.Fatal("内置预设不应允许删除")
	}
	if err := s.DeleteQuickCommand(``); err == nil {
		t.Fatal("空 uuid 不应允许删除")
	}
	if _, err := s.UpdateQuickCommand(&database.DBQuickCommandUpdate{
		Uuid: `builtin-redis-1`, Name: `x`,
	}); err == nil {
		t.Fatal("内置预设不应允许修改")
	}
}

func TestToQuickCommandView(t *testing.T) {
	m := &database.DBQuickCommand{
		Uuid: `u1`, Name: `n`, Command: `c`, DBType: database.TypeMySQL,
		Sort: 3, Builtin: false, Created: 123,
	}
	v := toQuickCommandView(m)
	if strings.Compare(v.Uuid, `u1`) != 0 || v.Sort != 3 || v.Created != 123 || v.Builtin {
		t.Fatalf("视图转换不符: %+v", v)
	}
}
