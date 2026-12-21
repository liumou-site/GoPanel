// main_test.go 包级 goleak 断言：下载流程会起后台 goroutine，
// 测试结束后不允许留下协程。升级中心的所有子测试（含下载重定向用例）共用这一入口。
package upgrade

import (
	"os"
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak。
func TestMain(m *testing.M) {
	// 双保险：测试进程内关闭看门狗派生（与 watchdog.go 的 *.test 后缀守卫叠加）。
	// applyPending / RestartProcess 的测试会触达 SpawnUpgradeWatchdog，若真派生，
	// *.test 子进程会重跑整套测试再派生 —— 指数级进程洪水打爆宿主内存。
	_ = os.Setenv(envWatchDisabled, `1`)
	goleak.VerifyTestMain(m)
}
