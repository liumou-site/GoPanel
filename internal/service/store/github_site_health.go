// github_site_health.go 加速站点健康巡检：内置/动态走内存状态，自定义落库。
//
// 参照 upstream 的 StartHealthLoop 模式：周期巡检 + 单站异步探测 + WaitAsync 排空；
// 探测算法复用 probeGithubMirror 的 HEAD 语义（405 视为可达）。
package service

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"
	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings/store"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// githubSiteHealthState 内置 / 动态站点的进程内健康状态（自定义站点以 DB 为准）。
type githubSiteHealthState struct {
	Online      string
	FailCount   int
	LastCheckAt uint
	Cooldown    uint
	LatencyMS   int64
	Error       string
}

var (
	githubSiteHealthMu   sync.RWMutex
	githubSiteHealth     = map[string]githubSiteHealthState{}
	githubSiteLoopOnce   sync.Once
	githubSiteSweeping   atomic.Bool
	githubSiteAsyncWg    sync.WaitGroup
	githubSiteLoopStop   = make(chan struct{})
	githubSiteLoopClosed sync.Once
)

// githubSiteHealthOf 读取内存健康状态；未探测过的站点视为 unknown。
func githubSiteHealthOf(prefix string) githubSiteHealthState {
	githubSiteHealthMu.RLock()
	defer githubSiteHealthMu.RUnlock()
	state, ok := githubSiteHealth[prefix]
	if !ok {
		return githubSiteHealthState{Online: githubsitedata.OnlineUnknown}
	}
	return state
}

// githubSiteHealthSet 写入单站点内存健康状态。
func githubSiteHealthSet(prefix string, state githubSiteHealthState) {
	githubSiteHealthMu.Lock()
	githubSiteHealth[prefix] = state
	githubSiteHealthMu.Unlock()
}

// githubSiteHealthForget 删除内存健康状态（站点删除 / 前缀变更时调用）。
func githubSiteHealthForget(prefix string) {
	githubSiteHealthMu.Lock()
	delete(githubSiteHealth, prefix)
	githubSiteHealthMu.Unlock()
}

// githubSiteMemoryCooldown 内置 / 动态站点是否处于冷却期。
func githubSiteMemoryCooldown(prefix string, now uint) bool {
	state := githubSiteHealthOf(prefix)
	return state.Cooldown > now && state.Cooldown != 0
}

// StartSiteHealthLoop 启动加速站点周期健康巡检（进程级单例，间隔取设置值）。
func StartSiteHealthLoop() {
	githubSiteLoopOnce.Do(func() {
		interval := githubSiteProbeInterval()
		logger.Info(`GitHub 加速站点健康巡检已启动`, zap.Int(`interval_minutes`, int(interval.Minutes())))
		go func() {
			timer := time.NewTimer(githubSiteSweepDelay)
			defer timer.Stop()
			for {
				select {
				case <-timer.C:
					githubSiteSweepIfIdle(context.Background())
					timer.Reset(interval)
				case <-githubSiteLoopStop:
					return
				}
			}
		}()
	})
}

// StopSiteHealthLoop 关停巡检循环（进程退出时调用；重复调用无副作用）。
func StopSiteHealthLoop() {
	githubSiteLoopClosed.Do(func() { close(githubSiteLoopStop) })
}

// githubSiteSweepDelay 首次巡检延迟（避免启动阶段与迁移/预热抢资源）。
const githubSiteSweepDelay = 15 * time.Second

// githubSiteProbeInterval 巡检间隔（取设置值，最小 1 分钟）。
func githubSiteProbeInterval() time.Duration {
	cfg := settingssvc.GithubAccelGet()
	minutes := cfg.ProbeIntervalMinutes
	if minutes < 1 || minutes > 1440 {
		minutes = githubsitedata.DefaultProbeInterval
	}
	return time.Duration(minutes) * time.Minute
}

// githubSiteSweepIfIdle 上一轮巡检未结束时跳过本轮，避免堆积。
func githubSiteSweepIfIdle(ctx context.Context) {
	if !githubSiteSweeping.CompareAndSwap(false, true) {
		return
	}
	defer githubSiteSweeping.Store(false)
	if _, err := GithubSiteProbeAll(ctx); err != nil {
		logger.Warn(`加速站点健康巡检失败`, zap.Error(err))
	}
}

// GithubSiteProbeAll 探测全部候选站点（内置 + 动态 + 启用的自定义），并按来源落状态。
func GithubSiteProbeAll(ctx context.Context) ([]AccelSiteView, error) {
	cfg := settingssvc.GithubAccelGet()
	candidates := githubSiteProbeCandidates(ctx, *cfg)
	if len(candidates) == 0 {
		return GithubSiteList(ctx)
	}
	results := probeGithubMirrors(ctx, candidates, GithubAccelProbeTarget())
	now := utilNowUnix()
	custom := map[string]*githubsitedata.Site{}
	if rows, err := siteRepo.List(); err == nil {
		for _, row := range rows {
			custom[row.Prefix] = row
		}
	}
	for _, probe := range results {
		online := githubsitedata.OnlineOff
		if probe.Reachable {
			online = githubsitedata.OnlineOn
		}
		if row, ok := custom[probe.Prefix]; ok {
			if probe.Reachable {
				if err := siteRepo.ResetHealth(row.Uuid, online, now); err != nil {
					logger.Warn(`自定义加速站点健康状态重置失败`, zap.String(`prefix`, probe.Prefix), zap.Error(err))
				}
				continue
			}
			if err := siteRepo.UpdateHealth(row.Uuid, online, now); err != nil {
				logger.Warn(`自定义加速站点健康状态写入失败`, zap.String(`prefix`, probe.Prefix), zap.Error(err))
			}
			continue
		}
		state := githubSiteHealthState{
			Online: online, FailCount: githubSiteHealthOf(probe.Prefix).FailCount,
			LastCheckAt: now, Cooldown: githubSiteHealthOf(probe.Prefix).Cooldown,
			LatencyMS: probe.LatencyMS, Error: probe.Error,
		}
		githubSiteHealthSet(probe.Prefix, state)
	}
	return GithubSiteList(ctx)
}

// githubSiteProbeCandidates 合并内置、动态与启用的自定义站点前缀并去重。
func githubSiteProbeCandidates(ctx context.Context, cfg settingsstore.GithubAccelSettings) []string {
	prefixes := append([]string(nil), cfg.Mirrors...)
	prefixes = append(prefixes, githubDynamicMirrorPrefixes(ctx, cfg)...)
	if rows, err := siteRepo.List(); err == nil {
		for _, row := range rows {
			if row.Enabled {
				prefixes = append(prefixes, row.Prefix)
			}
		}
	}
	out := make([]string, 0, len(prefixes))
	seen := map[string]bool{}
	for _, raw := range prefixes {
		prefix, ok := settingsstore.NormalizeMirrorPrefix(raw)
		if !ok || seen[prefix] {
			continue
		}
		seen[prefix] = true
		out = append(out, prefix)
	}
	sort.Strings(out)
	return out
}

// CheckSiteAsync 异步探测单个自定义站点（创建/编辑后立即触发，不阻塞请求）。
func CheckSiteAsync(uuid, source string) {
	githubSiteAsyncWg.Add(1)
	go func() {
		defer githubSiteAsyncWg.Done()
		defer func() {
			if r := recover(); r != nil {
				logger.Error(`加速站点异步探测 panic`, zap.String(`uuid`, uuid), zap.Any(`recover`, r))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), githubMirrorProbeTimeout)
		defer cancel()
		if err := GithubSiteCheckNow(ctx, uuid); err != nil {
			logger.Warn(`加速站点异步探测失败`, zap.String(`uuid`, uuid), zap.String(`source`, source), zap.Error(err))
		}
	}()
}

// WaitSiteAsync 等待异步单站探测结束（进程优雅退出前调用）。
func WaitSiteAsync(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		githubSiteAsyncWg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}
