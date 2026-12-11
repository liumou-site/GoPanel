package virus

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：本包有调度循环 / 启动扫描等常驻协程源（仅测试环境
// 不启动，但测试内直接调用的路径仍可能起协程），测试结束后残留协程直接失败。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
