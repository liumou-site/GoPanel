// main_test.go 包级 goleak 断言：并发安装用例会起协程，测试结束后不得遗留协程。
package setup

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
