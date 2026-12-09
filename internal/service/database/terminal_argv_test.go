package database

// terminal_argv_test.go 客户端 argv 组装的纯函数断言（不依赖宿主机是否装了客户端）。

import (
	"strings"
	"testing"
)

func TestMysqlArgvAndEnv(t *testing.T) {
	p := &terminalParams{Type: `mysql`}
	// 直接覆写客户端路径为占位值，绕开 hostCliPath 的环境探测
	p.CliPath = `mysql`
	applyHostCliArgs(p, hostConn{
		dbType: `mysql`, host: `10.0.0.7`, port: 3307,
		user: `root`, initial: `app`, pass: `p@ss word`,
	})
	joined := strings.Join(p.CliArgs, ` `)
	if strings.Contains(joined, `p@ss word`) {
		t.Fatalf("密码不得进 argv，实际 %q", joined)
	}
	if strings.Compare(joined, `-h 10.0.0.7 -P 3307 -u root app`) != 0 {
		t.Fatalf("MySQL 参数不符，实际 %q", joined)
	}
	if len(p.CliEnv) != 1 || strings.Compare(p.CliEnv[0], `MYSQL_PWD=p@ss word`) != 0 {
		t.Fatalf("密码应经 MYSQL_PWD 传递，实际 %v", p.CliEnv)
	}
}

func TestRedisArgvUsesAuthEnv(t *testing.T) {
	p := &terminalParams{Type: `redis`}
	p.CliPath = `redis-cli`
	applyHostCliArgs(p, hostConn{dbType: `redis`, host: `127.0.0.1`, port: 6379, pass: `secret`})
	if strings.Compare(strings.Join(p.CliArgs, ` `), `-h 127.0.0.1 -p 6379`) != 0 {
		t.Fatalf("Redis 参数不符，实际 %v", p.CliArgs)
	}
	if len(p.CliEnv) != 1 || strings.Compare(p.CliEnv[0], `REDISCLI_AUTH=secret`) != 0 {
		t.Fatalf("Redis 密码应经 REDISCLI_AUTH 传递，实际 %v", p.CliEnv)
	}
}
