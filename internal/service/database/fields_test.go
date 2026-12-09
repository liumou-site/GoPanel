// fields_test.go 创建实例「按类型定义连接字段」的校验回归。
package database

import (
	"errors"
	"strings"
	"testing"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// TestFieldsOfByType SQL/MongoDB 需要账号与初始库，缓存类一概不需要。
func TestFieldsOfByType(t *testing.T) {
	for _, typ := range []string{`mysql`, `mariadb`, `postgresql`, `mongodb`, `unknown`} {
		f := databasemodel.FieldsOf(typ)
		if !f.Username || !f.InitialDB || !f.PasswordRequiredForRemote || !f.TLS {
			t.Fatalf("FieldsOf(%q) = %+v，期望 SQL 类全字段", typ, f)
		}
	}
	for _, typ := range []string{`redis`, `valkey`, `REDIS`, `Valkey`} {
		f := databasemodel.FieldsOf(typ)
		if f.Username || f.InitialDB || f.PasswordRequiredForRemote || f.TLS {
			t.Fatalf("FieldsOf(%q) = %+v，期望缓存类无账号/初始库/密码必填/TLS", typ, f)
		}
	}
	if !databasemodel.ValidType(databasemodel.TypeValkey) {
		t.Fatal(`valkey 应是合法的实例类型`)
	}
	if got := databasemodel.NormalizeType(databasemodel.TypeValkey); strings.Compare(got, databasemodel.TypeRedis) != 0 {
		t.Fatalf("NormalizeType(valkey) = %q，期望 redis", got)
	}
}

// TestValidateCreateFieldsByType 账号/密码必填与否随类型变化，类型和来源仍要校验。
func TestValidateCreateFieldsByType(t *testing.T) {
	cases := []struct {
		name string
		req  databasemodel.DatabaseCreate
		want error
	}{
		{`远程 Redis 免账号免密码`, databasemodel.DatabaseCreate{
			Name: `cache`, Type: `redis`, From: `remote`, Address: `127.0.0.1`, Port: 6379,
		}, nil},
		{`远程 Valkey 免账号免密码`, databasemodel.DatabaseCreate{
			Name: `cache`, Type: `valkey`, From: `remote`, Address: `127.0.0.1`, Port: 6379,
		}, nil},
		{`SQL 缺账号`, databasemodel.DatabaseCreate{
			Name: `db`, Type: `mysql`, From: `remote`, Address: `127.0.0.1`, Password: `pwd`,
		}, ErrInvalidInput},
		{`SQL 远程缺密码`, databasemodel.DatabaseCreate{
			Name: `db`, Type: `mysql`, From: `remote`, Address: `127.0.0.1`, Username: `root`,
		}, ErrPasswordEmpty},
		{`SQL 本机容器免密`, databasemodel.DatabaseCreate{
			Name: `db`, Type: `mysql`, From: `local`, Address: `db`, Username: `root`,
		}, nil},
		{`SQL 带账号密码`, databasemodel.DatabaseCreate{
			Name: `db`, Type: `postgresql`, From: `remote`, Address: `127.0.0.1`,
			Username: `postgres`, Password: `pwd`,
		}, nil},
		{`未知类型`, databasemodel.DatabaseCreate{
			Name: `db`, Type: `oracle`, From: `remote`, Username: `root`, Password: `pwd`,
		}, ErrUnsupportedType},
		{`非法来源`, databasemodel.DatabaseCreate{
			Name: `db`, Type: `redis`, From: `cloud`, Address: `127.0.0.1`,
		}, ErrInvalidInput},
		{`缺实例名`, databasemodel.DatabaseCreate{
			Type: `redis`, From: `remote`, Address: `127.0.0.1`,
		}, ErrInvalidInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateCreate(&tc.req); !errors.Is(err, tc.want) {
				t.Fatalf("validateCreate() = %v，期望 %v", err, tc.want)
			}
		})
	}
}
