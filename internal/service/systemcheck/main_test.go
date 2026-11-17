// main_test.go 包级 goleak 断言：本包会并发采集各节点体检，并带一条每小时的
// 自动刷新常驻循环（auto.go），测试结束后不允许留下协程。
package systemcheck

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 自动体检循环：由面板启动时（routes）拉起，进程生命周期内常驻，
		// 不属于测试泄漏；测试本身不启动它。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/systemcheck.autoRefreshLoop"),
	)
}
