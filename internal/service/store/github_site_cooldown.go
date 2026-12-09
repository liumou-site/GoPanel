// github_site_cooldown.go 加速站点的失败计数、冷却跳过与半开恢复。
//
// 口径：下载失败按前缀累计；连续失败达到阈值后进入冷却期，候选构建时跳过；
// 冷却到期后允许半开尝试，成功即清零恢复，直连始终兜底。自定义站点落库，
// 内置 / 动态站点保留在进程内状态。
package service

import (
	"net/url"
	"strings"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// GithubSiteRecordFailure 下载失败时按前缀累计失败次数；达到阈值写入冷却截止时间。
// 找不到对应站点（直连目标 github.com 等）时静默返回。
func GithubSiteRecordFailure(prefix string) {
	if strings.Compare(prefix, ``) == 0 {
		return
	}
	now := utilNowUnix()
	if row, err := siteRepo.GetByPrefix(prefix); err == nil {
		cooldown := uint(0)
		if row.FailCount+1 >= githubsitedata.DefaultMaxFails {
			cooldown = now + githubsitedata.DefaultCooldownSecs
		}
		count, err := siteRepo.IncrFailCount(row.Uuid, cooldown)
		if err != nil {
			logger.Warn(`自定义加速站点失败计数失败`, zap.String(`prefix`, prefix), zap.Error(err))
			return
		}
		if count >= githubsitedata.DefaultMaxFails {
			logger.Warn(`自定义加速站点进入冷却期`,
				zap.String(`prefix`, prefix), zap.Int(`fail_count`, count),
				zap.Int64(`cooldown_seconds`, githubsitedata.DefaultCooldownSecs))
		}
		return
	}
	// 内置 / 动态站点：内存累计，达到阈值同样冷却
	state := githubSiteHealthOf(prefix)
	state.FailCount++
	if state.FailCount >= githubsitedata.DefaultMaxFails {
		state.Cooldown = now + githubsitedata.DefaultCooldownSecs
		logger.Warn(`内置/动态加速站点进入冷却期`,
			zap.String(`prefix`, prefix), zap.Int(`fail_count`, state.FailCount))
	}
	githubSiteHealthSet(prefix, state)
}

// GithubSiteRecover 半开探测 / 下载成功时恢复站点候选资格。
func GithubSiteRecover(prefix string) {
	if strings.Compare(prefix, ``) == 0 {
		return
	}
	if row, err := siteRepo.GetByPrefix(prefix); err == nil {
		if row.FailCount == 0 && row.CooldownUntil == 0 {
			return
		}
		if err := siteRepo.ResetHealth(row.Uuid, githubsitedata.OnlineOn, utilNowUnix()); err != nil {
			logger.Warn(`自定义加速站点恢复失败`, zap.String(`prefix`, prefix), zap.Error(err))
		}
		return
	}
	state := githubSiteHealthOf(prefix)
	if state.FailCount == 0 && state.Cooldown == 0 {
		return
	}
	state.FailCount = 0
	state.Cooldown = 0
	state.Online = githubsitedata.OnlineOn
	githubSiteHealthSet(prefix, state)
}

// githubCandidatePrefix 从候选 URL 提取站点前缀（scheme://host/）。
func githubCandidatePrefix(candidate string) string {
	parsed, err := url.Parse(candidate)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return ``
	}
	return parsed.Scheme + `://` + parsed.Host + `/`
}

// githubSiteUnavailable 判断前缀对应的站点是否不可用：停用或处于冷却期。
func githubSiteUnavailable(prefix string, now uint) bool {
	if row, err := siteRepo.GetByPrefix(prefix); err == nil {
		return !row.Available(now)
	}
	return githubSiteMemoryCooldown(prefix, now)
}

// filterAvailableGithubCandidates 过滤停用 / 冷却中的自定义站点；
// 非站点前缀（直连 github.com）与未登记前缀保持原样。
func filterAvailableGithubCandidates(candidates []string) []string {
	out := make([]string, 0, len(candidates))
	now := utilNowUnix()
	skipPrefixes := map[string]bool{}
	for _, candidate := range candidates {
		prefix := githubCandidatePrefix(candidate)
		if strings.Compare(prefix, ``) == 0 || skipPrefixes[prefix] {
			continue
		}
		if githubSiteUnavailable(prefix, now) {
			skipPrefixes[prefix] = true
			logger.Info(`加速站点不可用，跳过下载候选`, zap.String(`prefix`, prefix))
			continue
		}
		out = append(out, candidate)
	}
	if len(out) == 0 {
		return out
	}
	return out
}
