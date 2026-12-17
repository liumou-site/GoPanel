// goleak_test.go lxcapi 包的协程泄露断言（gvt go_leak 检查要求）。
//
// exec 桥 / 伪终端会起 goroutine；容器数字 ID 与自定义磁盘目录解析也在本包测试内；
// rootfs 复制进度采样（archive_rootfs 的 runWithProgress）同样起后台协程，
// 依赖 stop channel + WaitGroup 收尾 —— 泄漏由本 TestMain 兜底判红。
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
