// compose_exec_error_test.go 编排命令失败错误文案：应附带实际命令输出。
package container

import (
	"errors"
	"strings"
	"testing"
)

func TestComposeCommandErrorIncludesOutput(t *testing.T) {
	base := errors.New(`exit status 1`)
	err := composeCommandError(base, "Error response from daemon: port is already allocated\n")
	if err == nil || !strings.Contains(err.Error(), `exit status 1`) {
		t.Fatalf("应保留原始执行错误: %v", err)
	}
	if !strings.Contains(err.Error(), `port is already allocated`) {
		t.Fatalf("应附带命令实际输出: %v", err)
	}
	if !strings.Contains(err.Error(), `命令输出:`) {
		t.Fatalf("应包含命令输出标记: %v", err)
	}
}

func TestComposeCommandErrorEmptyOutput(t *testing.T) {
	base := errors.New(`exit status 1`)
	err := composeCommandError(base, `  `)
	if err != base {
		t.Fatalf("无输出时应原样返回错误，实际: %v", err)
	}
}

func TestComposeCommandErrorKeepsTailOnly(t *testing.T) {
	long := `HEAD_UNIQUE_PREFIX` + strings.Repeat(`A`, 500) + strings.Repeat(`b`, 300) + `TAIL_ERROR_MARKER`
	err := composeCommandError(errors.New(`exit status 1`), long)
	if err == nil || !strings.Contains(err.Error(), `TAIL_ERROR_MARKER`) {
		t.Fatalf("超长输出应保留末尾错误现场: %v", err)
	}
	if strings.Contains(err.Error(), `HEAD_UNIQUE_PREFIX`) || strings.Contains(err.Error(), `AAAA`) {
		t.Fatalf("超长输出应截掉前段: %v", err)
	}
	if !strings.Contains(err.Error(), `前略`) {
		t.Fatalf("截断时应提示前略: %v", err)
	}
}
