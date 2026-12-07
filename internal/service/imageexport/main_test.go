// main_test.go 包级 goleak 断言：本包会启动镜像导出归档清理循环，
// 测试进程必须证明除了该显式常驻循环外没有遗留协程。
package imageexport

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
