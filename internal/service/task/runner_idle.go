// runner_idle.go 执行 goroutine 的「跑完了没」自检面。
//
// 为什么单独一块：task_runner.go 只负责「怎么跑」，「任务真的结束了吗」是
// 测试收尾（以及任何要在任务结束后安全清理其产物的调用方）关心的事。
// 任务行落终态与 goroutine 退出之间有一个极短的窗口，卡在窗口里做清理
// 就会与收尾动作（关日志句柄 / 日志轮转）撞车 —— CI 现场见 task_test.go
// 的 waitDone 注释（TestTaskRecover 的 TempDir 清理判红）。
package task

// RunnersIdle 当前是否没有在跑的任务执行 goroutine（全部跑完并退出）。
//
// 语义是「此刻没有活着的执行体」：返回 true 之后再起任务，它不算在本次判断里。
// 仅供测试与排障使用 —— 生产路径不该据此做业务决策，
// 任务生命周期以任务行状态为唯一事实。
func RunnersIdle() bool {
	return runnerWG.Load() == 0
}
