// timesync_task.go NTP 服务器连通性测试的后台任务入口。
//
// 测试需要发起 UDP 查询并等待响应，直接塞进 HTTP handler 会让请求被网络
// 抖动拖住；这里复用任务中心：请求只创建任务并立即返回 task_id，查询结果
// 与过程输出写任务摘要 / 日志，前端用 TaskProgress 轮询展示。
package settings

import (
	"context"
	"fmt"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// TimeSyncTestTask 创建 NTP 连通性测试后台任务，返回任务 ID。
// 服务器地址先同步校验，非法输入直接返回错误（不产生失败任务）。
func TimeSyncTestTask(server string) (string, error) {
	servers, err := normalizeNTPServers([]string{server})
	if err != nil {
		return ``, err
	}
	target := servers[0]
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeSettings,
		Operate:      taskdata.OperateTimeSyncTest,
		Name:         fmt.Sprintf(`测试 NTP 服务 [%s]`, target),
		ResourceUuid: target, // 同一服务器防并发测试
	}, tasksvc.Step{Name: `查询 NTP 服务器`, Fn: timeSyncTestStep(target)})
}

// timeSyncTestStep 单服务器 SNTP 查询：只查偏移与往返耗时，不改系统时间。
func timeSyncTestStep(target string) tasksvc.StepFunc {
	return func(_ context.Context, r *tasksvc.Runner) error {
		host, port, _ := splitNTPHost(target) // 入口已校验，这里只用于日志
		r.Logf(`目标服务器：%s（UDP %s）`, target, port)
		res, err := sntpQuery(target, ntpQueryTimeout)
		if err != nil {
			return fmt.Errorf(`%s 连通性测试失败：%v`, host, err)
		}
		r.Logf(`查询成功：偏移 %dms，往返 %dms`, res.Offset.Milliseconds(), res.RTT.Milliseconds())
		r.SetResult(`%s：偏移 %dms，往返 %dms`, res.Server, res.Offset.Milliseconds(), res.RTT.Milliseconds())
		return nil
	}
}
