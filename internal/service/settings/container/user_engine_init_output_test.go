// user_engine_init_output_test.go 用户级引擎初始化错误后缀应保留完整输出。
package container

import (
	"strings"
	"testing"
)

func TestUserInitOutputSuffixKeepsFullOutput(t *testing.T) {
	long := `HEAD` + strings.Repeat(`y`, 1000) + `TAIL`
	got := userInitOutputSuffix(long)
	if !strings.Contains(got, `HEAD`) || !strings.Contains(got, `TAIL`) {
		t.Fatalf("输出后缀应保留完整内容: %s", got)
	}
}
