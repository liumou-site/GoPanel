package operationlog

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 模块级 goroutine 泄漏断言（安全加固变更同步确认）：审计日志由单条常驻协程串行落库，
// Close 负责收尾；任何测试遗留 worker 都会在这里暴露，而不是带到下一个用例。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
