// main_test.go 包级 goleak 断言：中间件测试完成后不得遗留协程。
package middleware

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// operationlog 服务的异步落库协程（auth 相关测试会启动进程级单例）。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/operationlog.(*Service).worker"),
	)
}
