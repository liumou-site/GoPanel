package app

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：本包有多处常驻协程（watch / boot / 堡垒机配置热加载），
// 测试结束后残留的 goroutine 会让本包测试直接失败，而不是留到线上靠 pprof 观察。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 包级常驻单例：进程存活期不退出的后台任务，不属于测试泄漏。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/bastion.auditWorker"),
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
		// 任务执行器（internal/service/task）的协程按任务生命周期退出：Runner.run 返回即结束，
		// LXC 镜像拉取的轮询协程同样随任务退出，都不属于常驻协程，故不进忽略列表。
		// 将来若出现真正的常驻调度循环，再在此补 IgnoreTopFunction。
	)
}

// 启动参数解析测试（TestParseArgs 系列）已随解析实现迁移到仓库根 cli_test.go
//（传参是入口 main.go 的职责，测试跟随实现）。
