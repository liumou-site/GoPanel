package hostnode

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：本包批量操作会并发起协程执行节点调用，
// 测试结束后不得遗留协程。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
