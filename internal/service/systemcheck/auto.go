// auto.go 体检快照的定期刷新：每小时自动采一轮，首页永远展示最近一次结果。
//
// 与「首页读快照」配套：首页不再因为用户访问而触发采集，那就要有人保证快照
// 不会长期停在几天前。这里用一条进程内的常驻循环（启动时补齐一次，之后按周期
// 刷新），采集口径与手动「重新体检」完全一致（RefreshOverview），因此
// 自动结果、手动结果、体检页结果永远是同一份判定。
package systemcheck

import (
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// autoRefreshInterval 自动体检周期：每小时一轮（体检结论是分钟级变化的东西，
// 再密只会让多主机形态下的 agent 请求变成噪音）。
const autoRefreshInterval = time.Hour

// autoRefreshOnce 保证进程内只有一条刷新循环。
var autoRefreshOnce sync.Once

// StartAutoRefresh 启动后台自动体检（幂等；进程生命周期内单 goroutine）。
//
// 启动时若上一次结果已过期（不存在 / 超过一个周期）先补采一次，之后按周期刷新；
// 未过期则等下一个周期，避免面板频繁重启把采集变成连发。
func StartAutoRefresh(nodes NodeLister) {
	autoRefreshOnce.Do(func() {
		go autoRefreshLoop(nodes, autoRefreshInterval)
	})
}

// autoRefreshLoop 定时刷新循环（常驻，进程退出即结束）。
func autoRefreshLoop(nodes NodeLister, interval time.Duration) {
	if interval <= 0 {
		interval = autoRefreshInterval
	}
	if needAutoRefresh() {
		refreshForAuto(nodes)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		refreshForAuto(nodes)
	}
}

// needAutoRefresh 上一次体检结果是否已过期（从未体检 / 超过一个周期）。
func needAutoRefresh() bool {
	summary := loadSnapshot()
	if summary == nil || summary.CollectedAt <= 0 {
		return true
	}
	return time.Since(time.Unix(summary.CollectedAt, 0)) >= autoRefreshInterval
}

// refreshForAuto 采一轮并落盘。后台循环不能因为一次采集异常就退出：
// panic 在这里兜住，失败（含全部节点不可达）留给下一个周期重试。
func refreshForAuto(nodes NodeLister) {
	defer func() {
		if r := recover(); r != nil {
			logger.Warn(`自动体检异常，等待下个周期重试`, zap.Any(`panic`, r))
		}
	}()
	summary := RefreshOverview(nodes)
	logger.Info(`自动体检完成`,
		zap.Int(`nodes`, summary.Total),
		zap.Int(`available`, summary.Available),
		zap.Int(`failed`, summary.Failed),
		zap.Int(`score`, summary.AvgScore))
}
