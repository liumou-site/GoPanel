// dump_output_test.go 数据库备份命令错误输出：保留完整 stderr / 命令输出。
package database

import (
	"strings"
	"testing"
)

func TestTrimOutputKeepsFullContent(t *testing.T) {
	long := `HEAD` + strings.Repeat(`x`, 1000) + `TAIL`
	if got := trimOutput([]byte(long)); strings.Compare(got, long) != 0 {
		t.Fatalf("trimOutput 不应截断内容，实际长度 %d", len(got))
	}
}

func TestGzipCommandOutputErrorIncludesStderr(t *testing.T) {
	_, err := gzipCommandOutput(`sh`, []string{`-c`, `echo stderr-detail >&2; exit 3`}, nil)
	if err == nil {
		t.Fatal("非零退出应返回错误")
	}
	if !strings.Contains(err.Error(), `stderr-detail`) {
		t.Fatalf("备份命令失败错误应包含 stderr 输出: %v", err)
	}
}
