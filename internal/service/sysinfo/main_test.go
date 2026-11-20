package sysinfo

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：指标采集有后台刷新类 goroutine，测试结束后残留
// 会让测试失败，而不是留到线上再排查。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
