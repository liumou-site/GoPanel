// goleak_test.go 包级 goroutine 泄漏门禁。
//
// 本包的常驻 goroutine 有两处：Reporter 的上报循环（Start 启动、
// 共享关闭时退出）与 ReportInstall 的安装期一次性上报（异步 + 5 秒超时，
// 请求完成后退出）。测试里起过的循环 / 异步上报若在测试结束后仍残留，
// 在这里报错，而不是留到线上再排查（与 store / database 等包同口径）；
// install_report_test.go 另有显式的 VerifyNone 单测双重把关。
package datashare

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 泄漏检查：上报循环相关测试均已等待「循环退出」后返回。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 测试里发起的 http 请求（假统计端）残留的请求取消协程，
		// 随连接关闭自然退出，与本包业务 goroutine 无关。
		goleak.IgnoreTopFunction("net/http.setRequestCancel.func4"),
	)
}
