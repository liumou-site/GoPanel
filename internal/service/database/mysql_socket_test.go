package database

import (
	"net"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestIsSocketAddr(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{`/run/mysqld/mysqld.sock`, true},
		{`  /var/run/mysqld.sock`, true}, // 允许前导空格
		{`127.0.0.1`, false},
		{`localhost`, false},
		{``, false},
	}
	for _, c := range cases {
		if got := isSocketAddr(c.addr); got != c.want {
			t.Errorf("isSocketAddr(%q) = %v, want %v", c.addr, got, c.want)
		}
	}
}

func TestFirstExistingSocket(t *testing.T) {
	dir := t.TempDir()
	sock := dir + "/test.sock"
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("建立临时 unix socket 失败: %v", err)
	}
	defer l.Close()

	got := firstExistingSocket([]string{`/nonexistent/a.sock`, sock, dir + "/b.sock"})
	if strings.Compare(got, sock) != 0 {
		t.Fatalf("firstExistingSocket 应返回 %s，实际 %s", sock, got)
	}
	// 全不存在
	if got := firstExistingSocket([]string{`/nonexistent/a.sock`, `/nonexistent/b.sock`}); strings.Compare(got, ``) != 0 {
		t.Fatalf("firstExistingSocket 全不存在应返回空，实际 %s", got)
	}
	// 路径存在但不是 socket（普通文件）应跳过
	file := dir + "/plain.txt"
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	if got := firstExistingSocket([]string{file}); strings.Compare(got, ``) != 0 {
		t.Fatalf("非 socket 文件应被跳过，实际 %s", got)
	}
}

func TestMysqlConnArgs(t *testing.T) {
	// socket 形态：只 -S + -u，不带端口
	got := mysqlConnArgs(`/run/mysqld/mysqld.sock`, 3306, `root`)
	if strings.Compare(strings.Join(got, " "), `-S /run/mysqld/mysqld.sock -u root`) != 0 {
		t.Fatalf("socket 参数不符，实际 %v", got)
	}
	// TCP 形态：带 -h/-P/-u
	got = mysqlConnArgs(`127.0.0.1`, 3306, `root`)
	if strings.Compare(strings.Join(got, " "), `-h 127.0.0.1 -P 3306 -u root`) != 0 {
		t.Fatalf("TCP 参数不符，实际 %v", got)
	}
}

func TestWrapMysqlAuthHint(t *testing.T) {
	sock := `/run/mysqld/mysqld.sock`
	authErr := &mysql.MySQLError{Number: 1698, Message: `Access denied for user 'root'@'localhost'`}

	// 免密 + 1698 → 追加提示
	got := wrapMysqlAuthHint(authErr, sock, ``)
	if got == nil || !strings.Contains(got.Error(), sock) || !strings.Contains(got.Error(), `unix_socket`) {
		t.Fatalf("免密 1698 应追加 socket 提示，实际 %v", got)
	}
	// 原始错误应可经 errors.Is 还原
	if !strings.Contains(got.Error(), `Access denied`) {
		t.Fatalf("原始错误文本应保留，实际 %v", got)
	}

	// 有密码的 1698 → 不追加提示（可能是密码真的错）
	got = wrapMysqlAuthHint(authErr, sock, `secret`)
	if strings.Contains(got.Error(), `unix_socket`) {
		t.Fatalf("有密码场景不应追加免密提示，实际 %v", got)
	}

	// 非 1698 错误 → 原样返回
	other := &mysql.MySQLError{Number: 2002, Message: `Can't connect`}
	got = wrapMysqlAuthHint(other, sock, ``)
	if strings.Contains(got.Error(), `unix_socket`) {
		t.Fatalf("非认证错误不应追加提示，实际 %v", got)
	}
}
