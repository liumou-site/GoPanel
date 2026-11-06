package database

import (
	"reflect"
	"testing"
)

func TestHostAdoptAddresses(t *testing.T) {
	sock := `/run/mysqld/mysqld.sock`
	cases := []struct {
		name     string
		dbType   string
		password string
		socket   string
		want     []string
	}{
		{"mysql 免密探测到 socket", `mysql`, ``, sock, []string{sock, `127.0.0.1`}},
		{"mariadb 免密无 socket", `mariadb`, ``, ``, []string{`127.0.0.1`}},
		{"mysql 有密码 socket 兜底", `mysql`, `secret`, sock, []string{`127.0.0.1`, sock}},
		{"mysql 有密码无 socket", `mysql`, `secret`, ``, []string{`127.0.0.1`}},
		{"postgresql 永不走 socket", `postgresql`, ``, sock, []string{`127.0.0.1`}},
		{"redis 永不走 socket", `redis`, ``, sock, []string{`127.0.0.1`}},
	}
	for _, c := range cases {
		got := hostAdoptAddresses(c.dbType, c.password, c.socket)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s：hostAdoptAddresses = %v，期望 %v", c.name, got, c.want)
		}
	}
}
