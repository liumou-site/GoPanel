// main_test.go 包级 goleak 断言：运行状态 / 引擎探测会并发启动 goroutine。
package service

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 数据库模块初始化时启动的常驻会话回收循环
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
		// 标准库 HTTP 客户端取消等待协程，由请求上下文结束自行回收
		goleak.IgnoreTopFunction("net/http.setRequestCancel.func4"),
		// 测试库连接池内部协程，随库关闭退出
		goleak.IgnoreAnyFunction("database/sql.(*DB).connectionCleaner"),
		goleak.IgnoreAnyFunction("database/sql.(*DB).connectionOpener"),
	)
}
