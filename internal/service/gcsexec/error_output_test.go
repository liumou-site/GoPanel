// error_output_test.go 命令失败错误附带输出尾部的回归测试。
package gcsexec

import (
	"errors"
	"strings"
	"testing"
)

func TestErrorWithOutput(t *testing.T) {
	base := errors.New(`exit status 1`)
	if err := ErrorWithOutput(nil, `boom`); err != nil {
		t.Fatalf("err 为 nil 应返回 nil: %v", err)
	}
	if err := ErrorWithOutput(base, `  `); err != base {
		t.Fatalf("无输出应原样返回错误: %v", err)
	}
	err := ErrorWithOutput(base, "stderr detail\n")
	if !strings.Contains(err.Error(), `exit status 1`) || !strings.Contains(err.Error(), `stderr detail`) {
		t.Fatalf("应包含错误与输出: %v", err)
	}
	long := `HEAD_MARKER` + strings.Repeat(`a`, 600) + `TAIL_MARKER`
	err = ErrorWithOutput(base, long)
	if !strings.Contains(err.Error(), `TAIL_MARKER`) || !strings.Contains(err.Error(), `前略`) {
		t.Fatalf("超长输出应保留末尾并标记前略: %v", err)
	}
	if strings.Contains(err.Error(), `HEAD_MARKER`) {
		t.Fatalf("超长输出应截断前段: %v", err)
	}
}
