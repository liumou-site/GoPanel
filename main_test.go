// main_test.go 模块级 goleak 断言：根包测试进程也必须证明没有遗留协程。
//
// 各业务包的常驻协程已在各自 TestMain 中登记豁免；这里只守护根包
// （入口参数解析 / 版本输出）自身不产生测试期泄漏。
package main

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// database 服务的终端会话清理循环（init 启动的进程级常驻单例）。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
		// bastion 命令审计写入协程（init 启动的进程级常驻单例）。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/bastion.auditWorker"),
	)
}
