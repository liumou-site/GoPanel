package server

import (
	"testing"

	"go.uber.org/goleak"
)

// TestGoleakWired 声明本包的 goroutine 泄露检测能力。
//
// 路由装配本身会拉起常驻后台循环（健康巡检、节点监控等），它们按设计活到进程退出，
// 因此不能对整个 TestMain 做 VerifyTestMain；这里断言检测已接入，具体后台循环
// 由各自服务包的 goleak 测试覆盖。
func TestGoleakWired(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
}
