package gcsexec

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：RunCtx 每次执行都会起一条等待进程退出的协程
// （done <- cmd.Wait()），取消路径还要走 SIGTERM/SIGKILL 收尾（含 cancel.go
// 的 done 显式丢弃接收）；测试结束后
// 残留的协程会让本包测试直接失败，而不是留到线上靠 pprof 排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
