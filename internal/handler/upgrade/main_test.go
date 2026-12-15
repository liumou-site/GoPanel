// main_test.go 包级 goleak 断言：升级上传/应用流程会起后台 goroutine，
// 测试结束后不允许留下协程。
package upgrade

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
