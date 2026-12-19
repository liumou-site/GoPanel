package statistics

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：仓库指标后台采集器（repo_query.go）与统计查询会起 goroutine，
// 测试结束后残留的 goroutine 会让本包测试直接失败，而不是留到线上靠 pprof 排查。
// 提交门禁（go_leak）依赖此入口断言测试不会泄漏协程。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
