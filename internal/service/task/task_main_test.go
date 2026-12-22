// task_main_test.go 为任务中心接入 goroutine 泄露断言（含运行中任务查询）。
//
// task_runner 会为每个任务起后台执行 goroutine；用 goleak 把「任务结束后
// 执行器是否真的退出」变成测试失败，而不是等到 CI 里进程/内存耗尽才发现。
package task

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
