// goleak_test.go 数据库包 goroutine 泄露门禁：监控采集、容器内命令执行与终端会话
// 都会起协程，docker.go 的引擎客户端复用与命令执行协程同样由本断言覆盖，
// 测试结束时必须只剩已知的常驻清理循环。
package database

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 终端会话注册表的常驻回收循环（init 启动），与 internal/app 的忽略口径一致
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
	)
}
