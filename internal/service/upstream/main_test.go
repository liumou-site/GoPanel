package upstream

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：健康检查按上游组并发探测并常驻调度，
// 测试结束后残留的 goroutine 会让本包测试失败，而不是留到线上靠 pprof 排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
