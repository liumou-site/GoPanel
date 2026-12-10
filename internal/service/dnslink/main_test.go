package dnslink

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：解析链路按数据源并发探测（sources.go 每个源一个协程），
// 测试结束后残留的 goroutine 会让本包测试失败，而不是留到线上靠 pprof 排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
