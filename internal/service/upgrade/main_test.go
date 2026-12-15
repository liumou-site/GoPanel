// main_test.go 包级 goleak 断言：下载流程会起后台 goroutine，
// 测试结束后不允许留下协程。升级中心的所有子测试共用这一入口。
package upgrade

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
