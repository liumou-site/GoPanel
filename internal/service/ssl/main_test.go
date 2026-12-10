package ssl

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：证书续期调度与 ACME 签发任务会起常驻协程，
// 测试结束后残留的 goroutine 会让本包测试失败，而不是留到线上靠 pprof 排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
