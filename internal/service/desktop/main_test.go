package desktop

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：本包有桥接泵（bridge pump）、x11vnc 进程回收、
// 就绪等待等 goroutine，测试结束后残留会让测试失败，而不是留到线上再排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
