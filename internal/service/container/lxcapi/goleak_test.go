// goleak_test.go lxcapi 包的协程泄露断言（gvt go_leak 检查要求）。
//
// exec 桥 / 伪终端会起 goroutine；容器数字 ID 状态读写也在本包测试内。
// 接入 goleak.VerifyTestMain 后，任何测试留下的 goroutine 都会让测试失败。
package lxcapi

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 全包协程泄露断言。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
