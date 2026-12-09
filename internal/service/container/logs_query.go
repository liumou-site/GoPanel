// logs_query.go 容器 / 编排日志：查询参数校验与 REST 一次性拉取。
//
// 参数面参考 1Panel 容器日志：末尾行数（tail）、时间范围（since 预设 / RFC3339 /
// Unix 秒 + until）、时间戳显示；实时追踪（follow）走 WS 流（logstream.go）。
// 日志流式机制（拆帧 / 合流 / 逐行输出）见 logs.go。
package container

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// 日志读取相关常量。
const (
	// logTailMax 末尾行数上限
	logTailMax = 10000
	// logLineMax 单行长度上限（bufio.Scanner 缓冲）
	logLineMax = 1 << 20
	// logCollectMax REST 一次性拉取的累计字节上限（超过置 truncated 并停止）
	logCollectMax = 8 << 20
)

// logSincePresets 时间范围预设（对齐 1Panel：全部 / 24h / 4h / 1h / 10m），
// 值直接透传给 Docker 守护进程（Go duration 相对时间）。
var logSincePresets = map[string]string{
	`all`: ``, `24h`: `24h`, `4h`: `4h`, `1h`: `1h`, `10m`: `10m`,
}

// NormalizeLogQuery 校验并归一化日志查询参数（REST 与 WS 流共用）。
func NormalizeLogQuery(q *containerdata.LogQuery) error {
	q.Type = strings.ToLower(strings.TrimSpace(q.Type))
	q.Container = strings.TrimSpace(q.Container)
	q.Compose = strings.TrimSpace(q.Compose)
	switch q.Type {
	case `container`:
		if strings.Compare(q.Container, ``) == 0 {
			return fmt.Errorf(`container 参数不能为空`)
		}
	case `compose`:
		if strings.Compare(q.Compose, ``) == 0 {
			return fmt.Errorf(`compose 参数不能为空`)
		}
	default:
		return fmt.Errorf(`type 仅支持 container / compose`)
	}
	if q.Tail < 0 || q.Tail > logTailMax {
		return fmt.Errorf(`tail 取值范围 0（全部）~ %d`, logTailMax)
	}
	if err := validateLogTime(q.Since, `since`); err != nil {
		return err
	}
	return validateLogTime(q.Until, `until`)
}

// validateLogTime 校验时间参数：空白放行、预设放行、RFC3339 与 Unix 秒放行。
func validateLogTime(value, field string) error {
	value = strings.TrimSpace(value)
	if strings.Compare(value, ``) == 0 || strings.Compare(value, `all`) == 0 {
		return nil
	}
	if _, ok := logSincePresets[value]; ok {
		return nil
	}
	if _, err := time.Parse(time.RFC3339, value); err == nil {
		return nil
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 {
		return nil
	}
	return fmt.Errorf(`%s 仅支持预设（all/24h/4h/1h/10m）、RFC3339 或 Unix 秒`, field)
}

// ContainerLogs 一次性读取容器日志（REST；follow 语义被忽略，追踪走 WS 流）。
func (s *Service) ContainerLogs(q containerdata.LogQuery) (*containerdata.LogsResult, error) {
	q.Follow = false
	logs, truncated, err := s.collectStream(q)
	if err != nil {
		return nil, err
	}
	return &containerdata.LogsResult{Logs: logs, Truncated: truncated}, nil
}

// ComposeLogs 一次性聚合编排项目日志（REST；多容器每行带 [容器名] 前缀）。
func (s *Service) ComposeLogs(q containerdata.LogQuery) (*containerdata.ComposeLogsView, error) {
	q.Follow = false
	logs, truncated, err := s.collectStream(q)
	if err != nil {
		return nil, err
	}
	return &containerdata.ComposeLogsView{Logs: logs, Truncated: truncated}, nil
}

// collectStream 一次性拉取并拼接日志文本（累计超限置 truncated 并停止读取）。
func (s *Service) collectStream(q containerdata.LogQuery) (string, bool, error) {
	ctx, cancel := withTimeout(actionTimeout)
	defer cancel()
	var mu sync.Mutex
	var sb strings.Builder
	truncated := false
	sink := func(l containerdata.LogLine) {
		mu.Lock()
		defer mu.Unlock()
		if truncated {
			return
		}
		if int64(sb.Len())+int64(len(l.Data))+1 > logCollectMax {
			truncated = true
			cancel()
			return
		}
		sb.WriteString(l.Data)
		sb.WriteString("\n")
	}
	err := s.StreamLogs(ctx, q, sink)
	return sb.String(), truncated, err
}
