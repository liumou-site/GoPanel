package aiassistant

import (
	"fmt"
	"strings"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	notifiesvc "cnb.cool/liumou178/GoPanel/internal/service/notify"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 日志与通知查看的默认/上限参数。
const (
	defaultLogTail    = 100 // 任务/容器日志默认尾部行数
	maxLogTail        = 500
	defaultNotifySize = 20
	maxNotifySize     = 50
	timeLayout        = `2006-01-02 15:04:05`
)

// AppLogs 应用安装等后台任务：task_id 留空列出最近任务摘要，
// 填写时返回该任务的日志尾部（tasklog 读取自身有界，这里再做字符预算截断）。
func (s *Service) AppLogs(taskID string, tail int) (any, error) {
	if logsEnabled, _ := s.viewAvailability(); !logsEnabled {
		return nil, fmt.Errorf(`AI 日志查看未开启，请在 AI 助手设置中打开权限`)
	}
	tail = normalizeTail(tail)
	if id := strings.TrimSpace(taskID); strings.Compare(id, ``) != 0 {
		if _, err := tasksvc.Svc.Get(id); err != nil {
			return nil, fmt.Errorf(`任务不存在：%s`, id)
		}
		logs, err := tasksvc.Svc.Logs(id)
		if err != nil {
			return nil, fmt.Errorf(`读取任务日志失败：%v`, err)
		}
		if strings.Compare(logs, ``) == 0 {
			logs = `（任务暂无日志输出）`
		}
		truncated := len(logs) > toolResultMaxChars
		return map[string]any{
			`task_id`: id, `tail`: tail,
			`logs`: truncate(logs, toolResultMaxChars), `truncated`: truncated,
		}, nil
	}
	rows, total, err := tasksvc.Svc.List(&taskdata.QueryRequest{Page: 1, Size: 10})
	if err != nil {
		return nil, fmt.Errorf(`读取任务列表失败：%v`, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]any{
			`task_id`: row.Id, `type`: row.Type, `operate`: row.Operate,
			`name`: row.Name, `status`: row.Status, `progress`: row.Progress,
			`current_step`: row.CurrentStep, `error_msg`: row.ErrorMsg,
			`updated`: time.Unix(util.ToInt64(row.Updated), 0).Format(timeLayout),
		})
	}
	return map[string]any{
		`total`: total, `items`: items,
		`hint`: `如需某个任务的完整日志，用它的 task_id 再调一次本工具`,
	}, nil
}

// ContainerLogs 容器运行日志（复用容器管理域的一次性拉取，含字节上限保护）。
func (s *Service) ContainerLogs(container string, tail int, since string) (any, error) {
	if logsEnabled, _ := s.viewAvailability(); !logsEnabled {
		return nil, fmt.Errorf(`AI 日志查看未开启，请在 AI 助手设置中打开权限`)
	}
	container = strings.TrimSpace(container)
	if strings.Compare(container, ``) == 0 {
		return nil, fmt.Errorf(`container 不能为空（容器 ID 或名称）`)
	}
	result, err := containersvc.Svc.ContainerLogs(containerdata.LogQuery{
		Type: `container`, Container: container,
		Tail: normalizeTail(tail), Since: strings.TrimSpace(since), Timestamps: true,
	})
	if err != nil {
		return nil, fmt.Errorf(`读取容器日志失败：%v`, err)
	}
	logs := result.Logs
	if strings.Compare(logs, ``) == 0 {
		logs = `（该时间范围内没有日志输出）`
	}
	truncated := result.Truncated || len(logs) > toolResultMaxChars
	return map[string]any{
		`container`: container, `tail`: normalizeTail(tail),
		`since`: strings.TrimSpace(since),
		`logs`:  truncate(logs, toolResultMaxChars), `truncated`: truncated,
	}, nil
}

// Notifications 站内通知列表（时间倒序；仅读取，不做任何已读/删除操作）。
func (s *Service) Notifications(level string, unreadOnly bool, limit int) (any, error) {
	if logsEnabled, _ := s.viewAvailability(); !logsEnabled {
		return nil, fmt.Errorf(`AI 通知查看未开启，请在 AI 助手设置中打开权限`)
	}
	if limit <= 0 {
		limit = defaultNotifySize
	}
	if limit > maxNotifySize {
		limit = maxNotifySize
	}
	read := ``
	if unreadOnly {
		read = `unread`
	}
	resp, err := notifiesvc.Svc.Page(&notifydata.QueryRequest{
		Level: strings.TrimSpace(level), Read: read, Page: 1, Size: limit,
	})
	if err != nil {
		return nil, fmt.Errorf(`读取通知失败：%v`, err)
	}
	items := make([]map[string]any, 0, len(resp.List))
	for _, msg := range resp.List {
		items = append(items, map[string]any{
			`id`: msg.ID, `level`: msg.Level, `title`: msg.Title,
			`content`: truncate(msg.Content, 500), `read`: msg.Read,
			`node`:    msg.NodeName,
			`created`: time.Unix(msg.CreatedAt, 0).Format(timeLayout),
		})
	}
	return map[string]any{
		`total`: resp.Total, `unread`: resp.Unread, `items`: items,
	}, nil
}

// viewAvailability 返回（日志查看, 直控）开关快照，供新工具守卫使用。
func (s *Service) viewAvailability() (logs, direct bool) {
	st := s.ToolSettings()
	return st.LogsViewEnabled, st.DirectActionEnabled
}

// normalizeTail 归一化日志尾部行数。
func normalizeTail(tail int) int {
	if tail <= 0 {
		return defaultLogTail
	}
	if tail > maxLogTail {
		return maxLogTail
	}
	return tail
}
