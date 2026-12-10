package servicemgr

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：服务状态探测按引擎并发采样、容器事件监听常驻，
// 测试结束后残留的 goroutine 会让本包测试失败，而不是留到线上靠 pprof 排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
