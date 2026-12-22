// task_query.go 任务中心的查询能力（列表 / 详情 / 日志 / 删除 / 运行计数）。
package task

import (
	"fmt"
	"strings"
	"time"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	tasklog "cnb.cool/liumou178/GoPanel/internal/service/tasklog"

	"go.uber.org/zap"
)

// List 分页查询任务（列表不含日志正文）
func (s *Service) List(query *taskdata.QueryRequest) ([]*taskdata.Task, int64, error) {
	query.Normalize()
	rows, total, err := taskRepo().List(query)
	if err == nil {
		fillArtifactExpiry(rows...)
		stampServerTime(rows...)
	}
	return rows, total, err
}

// stampServerTime 给查询结果盖上服务器当前时间，供前端按服务端时钟计算耗时。
func stampServerTime(rows ...*taskdata.Task) {
	now := uint(time.Now().Unix()) // #nosec G115 -- 服务器当前 Unix 秒级时间戳恒为正且远小于 uint 上限
	for _, row := range rows {
		if row != nil {
			row.ServerTime = now
		}
	}
}

// Get 查询任务详情。
//
// 详情里的 logs 取任务日志**文件**的渲染结果（折叠覆盖行）：这样超大日志
// 也只读文件、不占数据库，前端轮询详情即可看到实时进度。文件不存在时退回
// 任务行里的尾部片段（面板重启后日志文件可能已被轮转清理）。
func (s *Service) Get(id string) (*taskdata.Task, error) {
	m, err := taskRepo().GetBy(id)
	if err != nil {
		return nil, err
	}
	if text := tasklog.ReadRendered(m.Id, m.Type, 0); strings.Compare(text, ``) != 0 {
		m.Logs = text
	}
	fillArtifactExpiry(m)
	stampServerTime(m)
	return m, nil
}

// Logs 读取任务日志（不查任务行，供前端高频轮询实时进度）。
// 文件不存在时返回任务行里的尾部片段（兜底），两者都没有则为空串。
func (s *Service) Logs(id string) (string, error) {
	m, err := taskRepo().GetBy(id)
	if err != nil {
		return ``, err
	}
	if text := tasklog.ReadRendered(m.Id, m.Type, 0); strings.Compare(text, ``) != 0 {
		return text, nil
	}
	return m.Logs, nil
}

// LogsPage 增量读取任务日志。
// offset < 0 表示首屏：返回折叠后的日志文本，并把 offset 置为当前文件大小；
// offset >= 0 表示增量轮询：只返回该偏移之后新增的原文，避免每秒重读 2MB。
func (s *Service) LogsPage(id string, offset int64) (tasklog.Chunk, error) {
	m, err := taskRepo().GetBy(id)
	if err != nil {
		return tasklog.Chunk{}, err
	}
	if offset < 0 {
		text := tasklog.ReadRendered(m.Id, m.Type, 0)
		if strings.Compare(text, ``) == 0 {
			text = m.Logs
		}
		size := tasklog.Size(m.Id, m.Type)
		return tasklog.Chunk{Content: text, Offset: size, Size: size}, nil
	}
	chunk := tasklog.ReadFrom(m.Id, m.Type, offset)
	if strings.Compare(chunk.Content, ``) == 0 && chunk.Size == 0 && strings.Compare(m.Logs, ``) != 0 && !tasklog.Exists(m.Id, m.Type) {
		// 日志文件已被轮转/清理：退回任务行里的尾部片段，并标记 reset 让前端
		// 整体替换而不是每轮追加同一段兜底文本。
		chunk.Content = m.Logs
		chunk.Offset = 0
		chunk.Reset = true
	}
	return chunk, nil
}

// RunningByResource 查询指定资源当前运行中的任务（不存在返回 nil, nil）。
func (s *Service) RunningByResource(typ, resourceUuid string) (*taskdata.Task, error) {
	m, err := taskRepo().GetRunningByResource(typ, resourceUuid)
	if err != nil {
		return nil, err
	}
	stampServerTime(m)
	return m, nil
}

// Delete 删除任务记录（运行中的任务不可删除，先取消）；任务日志文件一并清理
func (s *Service) Delete(id string) error {
	m, err := taskRepo().GetBy(id)
	if err != nil {
		return err
	}
	if !m.IsTerminal() {
		return fmt.Errorf(`任务仍在执行，请先取消再删除`)
	}
	if err := taskRepo().Delete(id); err != nil {
		return err
	}
	removeArtifact(m)
	if err := tasklog.Remove(m.Id, m.Type); err != nil {
		// 日志文件删不掉不影响任务记录已删除的结论，只告警
		logger.Warn(`任务日志文件删除失败`, zap.String(`id`, m.Id), zap.Error(err))
	}
	return nil
}

// RunningCount 运行中的任务数（菜单角标）
func (s *Service) RunningCount() (int64, error) {
	return taskRepo().CountRunning()
}

// MarkRunningFailed 启动恢复：遗留的运行中任务置为失败
func (s *Service) MarkRunningFailed(reason string) (int64, error) {
	taskPersistMu.Lock()
	defer taskPersistMu.Unlock()
	count, err := taskRepo().MarkRunningFailed(reason)
	if err != nil {
		return count, err
	}
	// 运行器可能还没退出（测试 / 极端时序）：给它打上恢复标记，后续
	// persist / finish 不得再把 failed 覆盖回 running / success。
	s.mu.Lock()
	for id := range s.cancels {
		s.recovered[id] = reason
	}
	s.mu.Unlock()
	return count, nil
}
