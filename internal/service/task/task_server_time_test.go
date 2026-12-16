package task

import (
	"context"
	"testing"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
)

// 查询接口必须带上 server_time：前端靠它校准「已耗时」，缺了就会退回用浏览器时钟。
func TestTaskQueryStampsServerTime(t *testing.T) {
	svc := newTestService(t)
	id, err := svc.Start(StartOptions{Type: taskdata.TypeLXC, Operate: taskdata.OperateLXCClone, Name: `克隆容器 [a → b]`},
		Step{Name: `准备`, Fn: func(_ context.Context, _ *Runner) error { return nil }},
	)
	if err != nil {
		t.Fatalf(`创建任务失败: %v`, err)
	}
	m := waitDone(t, 3*time.Second, svc, id)
	if diff := int64(m.ServerTime) - time.Now().Unix(); m.ServerTime == 0 || diff < -5 || diff > 5 {
		t.Fatalf(`详情 server_time 未按服务器当前时间填充: %d`, m.ServerTime)
	}
	rows, _, err := svc.List(&taskdata.QueryRequest{Page: 1, Size: 10})
	if err != nil || len(rows) == 0 {
		t.Fatalf(`列表查询失败: rows=%d err=%v`, len(rows), err)
	}
	if rows[0].ServerTime == 0 {
		t.Fatalf(`列表 server_time 未填充`)
	}
}
