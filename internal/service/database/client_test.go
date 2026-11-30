package database

// client_test.go DBInfo.DSN 的 TCP 与 Unix Socket 双分支语义。

import (
	"strings"
	"testing"
)

func TestDSNTCP(t *testing.T) {
	dsn, err := DBInfo{Type: `mysql`, Address: `127.0.0.1`, Port: 3306, Username: `u`, Password: `p`}.DSN()
	if err != nil {
		t.Fatalf("TCP DSN 构建失败: %v", err)
	}
	if !strings.Contains(dsn, `tcp(127.0.0.1:3306)`) {
		t.Fatalf("TCP 模式应生成 tcp(...) DSN，实际 %s", dsn)
	}
}

func TestDSNUnixSocket(t *testing.T) {
	dsn, err := DBInfo{Type: `mariadb`, Address: `/run/mysqld/mysqld.sock`, Username: `root`}.DSN()
	if err != nil {
		t.Fatalf("Socket DSN 构建失败: %v", err)
	}
	if !strings.Contains(dsn, `unix(/run/mysqld/mysqld.sock)`) {
		t.Fatalf("地址以 / 开头应生成 unix(...) DSN，实际 %s", dsn)
	}
	// socket 模式下端口不参与连接地址
	if strings.Contains(dsn, `tcp(`) {
		t.Fatalf("socket 模式不应回退 TCP，实际 %s", dsn)
	}
}

func TestDSNIPv6Host(t *testing.T) {
	dsn, err := DBInfo{Type: `mysql`, Address: `2001:db8::1`, Port: 3306, Username: `u`, Password: `p`}.DSN()
	if err != nil {
		t.Fatalf("IPv6 DSN 构建失败: %v", err)
	}
	if !strings.Contains(dsn, `tcp([2001:db8::1]:3306)`) {
		t.Fatalf("IPv6 地址应加方括号，实际 %s", dsn)
	}
}
