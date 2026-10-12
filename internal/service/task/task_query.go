// task_query.go 任务中心的查询能力（列表 / 详情 / 删除 / 运行计数）。
package task

import (
	"fmt"

	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"
)

// List 分页查询任务（列表不含日志正文）
func (s *Service) List(query *taskdata.QueryRequest) ([]*taskdata.Task, int64, error) {
	query.Normalize()
	return taskRepo().List(query)
}

// Get 查询任务详情（含日志）
func (s *Service) Get(id string) (*taskdata.Task, error) {
	return taskRepo().GetBy(id)
}

// Delete 删除任务记录（运行中的任务不可删除，先取消）
func (s *Service) Delete(id string) error {
	m, err := taskRepo().GetBy(id)
	if err != nil {
		return err
	}
	if !m.IsTerminal() {
		return fmt.Errorf(`任务仍在执行，请先取消再删除`)
	}
	return taskRepo().Delete(id)
}

// RunningCount 运行中的任务数（菜单角标）
func (s *Service) RunningCount() (int64, error) {
	return taskRepo().CountRunning()
}

// MarkRunningFailed 启动恢复：遗留的运行中任务置为失败
func (s *Service) MarkRunningFailed(reason string) (int64, error) {
	return taskRepo().MarkRunningFailed(reason)
}
