// goleak_test.go nerdctlapi 包的协程泄露断言（gvt go_leak 检查要求）。
//
// 适配桥通过后台 goroutine 提供 Unix socket 服务；测试结束后残留的
// goroutine 会让本包测试直接失败，而不是留到线上靠 pprof 排查。
package nerdctlapi

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 全包协程泄露断言。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
