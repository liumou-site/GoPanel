// store_exec_output_test.go 商店 compose 错误输出拼接：完整保留且幂等不重复。
package service

import (
	"errors"
	"strings"
	"testing"
)

func TestComposeErrWithOutputFullAndIdempotent(t *testing.T) {
	base := errors.New(`exit status 1`)
	long := `HEAD_MARK` + strings.Repeat(`x`, 2000) + `TAIL_MARK`
	first := composeErrWithOutput(base, long)
	if first == nil {
		t.Fatal("应返回错误")
	}
	if !strings.Contains(first.Error(), `HEAD_MARK`) || !strings.Contains(first.Error(), `TAIL_MARK`) {
		t.Fatalf("应保留完整命令输出: %v", first)
	}
	if strings.Count(first.Error(), `命令输出:`) != 1 {
		t.Fatalf("命令输出标记出现次数异常: %v", first)
	}
	second := composeErrWithOutput(first, long)
	if strings.Compare(first.Error(), second.Error()) != 0 {
		t.Fatalf("重复拼接应幂等: first=%q second=%q", first.Error(), second.Error())
	}
}
