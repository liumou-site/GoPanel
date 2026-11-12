package database

import (
	"testing"

	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"
)

func TestDbTypeOf(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", dbmodel.TypeMySQL}, // 空类型回落 mysql
		{dbmodel.TypePostgresql, dbmodel.TypePostgresql},
		{dbmodel.TypeRedis, dbmodel.TypeRedis},
		{dbmodel.TypeMariaDB, dbmodel.TypeMariaDB}, // 原样保留，不归一化
	}
	for _, tc := range cases {
		if got := dbTypeOf(&dbmodel.DatabaseUser{Type: tc.in}); got != tc.want {
			t.Errorf("dbTypeOf(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}
