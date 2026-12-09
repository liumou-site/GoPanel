// pidfile_test.go PID 文件管理的单元测试：写入 / 读取 / 竞态保护。
// 全部操作限制在临时目录内，不触碰真实 /run。
package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestPIDFileRoundTrip 写入后能读回自身进程号
func TestPIDFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), pidFileName)
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	if got := readPID(path); got != os.Getpid() {
		t.Fatalf(`readPID = %d, want %d`, got, os.Getpid())
	}
}

// TestReadPIDInvalid 非法内容（空 / 非数字 / 负数 / 缺失）返回 0
func TestReadPIDInvalid(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		`empty.txt`:  ``,
		`text.txt`:   `abc`,
		`neg.txt`:    `-5`,
		`spaces.txt`: `  12  `,
	}
	for name, content := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		got := readPID(path)
		if strings.Compare(name, `spaces.txt`) == 0 {
			if got != 12 {
				t.Fatalf(`readPID(带空白) = %d, want 12`, got)
			}
			continue
		}
		if got != 0 {
			t.Fatalf(`readPID(%s) = %d, want 0`, name, got)
		}
	}
	if got := readPID(filepath.Join(dir, `missing.pid`)); got != 0 {
		t.Fatalf(`缺失文件应返回 0, got %d`, got)
	}
}

// TestReleasePIDFileGuard 竞态保护：文件内容非自身 PID 时不删除
func TestReleasePIDFileGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), pidFileName)
	// 模拟文件已被新实例覆写（内容非本进程）
	if err := os.WriteFile(path, []byte(`999999`), 0o644); err != nil {
		t.Fatal(err)
	}
	acquiredPIDFile = path
	ReleasePIDFile()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(`非自身 PID 的文件不应被删除`)
	}
	// 内容为自身 PID 时正常清除（重新 acquire 语义：一次 Release 对应一次 Acquire）
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
	acquiredPIDFile = path
	ReleasePIDFile()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(`自身 PID 的文件应被清除`)
	}
	if strings.Compare(acquiredPIDFile, ``) != 0 {
		t.Fatal(`Release 后应清空 acquired 记录`)
	}
}

// TestProcessAliveSelf 当前进程应被判定为存活（unix 平台走 kill -0）
func TestProcessAliveSelf(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Fatal(`当前进程应判定存活`)
	}
	if processAlive(-1) {
		t.Fatal(`非法 PID 不应判定存活`)
	}
}
