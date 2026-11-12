// forward_goleak_test.go goroutine 泄露检查入口：本包有后台转发巡检循环
// （forward_monitor）与 socat 进程 Wait 回收协程，测试结束后残留会让测试失败，
// 而不是留到线上再排查。
package firewall

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 测试发起的 http 请求残留的取消协程，随连接关闭自然退出
		goleak.IgnoreTopFunction("net/http.setRequestCancel.func4"),
	)
}
