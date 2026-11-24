// query.go 公共统计页的只读聚合。
//
// 全部接口都不返回安装 ID / IP / 最近上报时间：统计页是公开页面，
// 聚合结果足以回答「有多少人在用、哪些应用最受欢迎」，
// 单台实例的可识别信息一条都不出去。
package statistics

import (
	"fmt"
	"sort"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// activeWindow 活跃实例窗口（最近 30 天有上报即算活跃）。
const activeWindow = 30 * 24 * 3600

// 排行 / 分布的默认返回条数
const (
	defaultVersionLimit = 10 // 版本分布条数
	defaultArchLimit    = 10 // 架构分布条数
	defaultAppLimit     = 20 // 应用排行条数
	defaultTrendDays    = 30 // 新增安装趋势天数
)

// Overview 统计概览。
func (s *Service) Overview() (*statdata.Overview, error) {
	singles, err := s.repo.SumInstallations()
	if err != nil {
		return nil, fmt.Errorf(`汇总安装计数失败: %w`, err)
	}
	instances, err := s.repo.CountInstallations()
	if err != nil {
		return nil, fmt.Errorf(`统计实例总数失败: %w`, err)
	}
	active, err := s.repo.CountActiveInstallations(activeSince())
	if err != nil {
		return nil, fmt.Errorf(`统计活跃实例失败: %w`, err)
	}
	return &statdata.Overview{
		TotalInstalls:   singles.Installs,
		TotalInstances:  instances,
		TotalUpgrades:   singles.Upgrades,
		UpgradeFailed:   singles.UpgradeFailed,
		ActiveInstances: active,
		TotalApps:       singles.Apps,
		UpdatedAt:       time.Now().Unix(),
	}, nil
}

// Versions 版本号分布（按实例数降序）。
func (s *Service) Versions(limit int) ([]*statdata.VersionRank, error) {
	rows, err := s.repo.TopVersions(normalizeLimit(limit, defaultVersionLimit))
	if err != nil {
		return nil, fmt.Errorf(`查询版本分布失败: %w`, err)
	}
	return rows, nil
}

// Archs 架构分布（按实例数降序）。
func (s *Service) Archs(limit int) ([]*statdata.ArchRank, error) {
	rows, err := s.repo.TopArchs(normalizeLimit(limit, defaultArchLimit))
	if err != nil {
		return nil, fmt.Errorf(`查询架构分布失败: %w`, err)
	}
	return rows, nil
}

// Apps 应用安装次数排行（installs = 装着该应用的实例数）。
func (s *Service) Apps(limit int) ([]*statdata.AppRank, error) {
	rows, err := s.repo.TopApps(normalizeLimit(limit, defaultAppLimit), 0)
	if err != nil {
		return nil, fmt.Errorf(`查询应用排行失败: %w`, err)
	}
	return rows, nil
}

// Trend 最近 days 天的新增安装趋势（缺失的日期补 0，前端不必自己补洞）。
func (s *Service) Trend(days int) ([]statdata.TrendPoint, error) {
	days = normalizeLimit(days, defaultTrendDays)
	loc := time.Now().Location()
	start := startOfDay(time.Now().AddDate(0, 0, -(days - 1)))
	stamps, err := s.repo.Trend(util.ToUint(start.Unix()))
	if err != nil {
		return nil, fmt.Errorf(`查询新增趋势失败: %w`, err)
	}
	counts := make(map[string]int64, len(stamps))
	for _, ts := range stamps {
		counts[time.Unix(util.ToInt64(ts), 0).In(loc).Format(`2006-01-02`)]++
	}
	out := make([]statdata.TrendPoint, 0, days)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format(`2006-01-02`)
		out = append(out, statdata.TrendPoint{Date: day, Installs: counts[day]})
	}
	return out, nil
}

// AppInstallCounts 批量查询应用安装次数（主程序商店页按安装次数排序用）。
// 返回以规范化应用标识为键的计数；未出现过的应用按 0 处理（由调用方兜底）。
func (s *Service) AppInstallCounts(idents []string) (map[string]int64, error) {
	normalized := make([]string, 0, len(idents))
	seen := make(map[string]struct{}, len(idents))
	for _, ident := range idents {
		key := statdata.NormalizeAppIdent(ident)
		if key == `` {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, key)
	}
	if len(normalized) == 0 {
		return map[string]int64{}, nil
	}
	counts, err := s.repo.AppInstalls(normalized)
	if err != nil {
		return nil, fmt.Errorf(`查询应用安装次数失败: %w`, err)
	}
	return counts, nil
}

// SortAppsByIdent 按安装次数对标识切片排序（计数相同保持原有相对顺序）。
// 供调用方在「没有应用清单、只有标识」的场景复用同一套排序口径。
func SortAppsByIdent(idents []string, counts map[string]int64) []string {
	out := append([]string(nil), idents...)
	sort.SliceStable(out, func(i, j int) bool {
		return counts[statdata.NormalizeAppIdent(out[i])] > counts[statdata.NormalizeAppIdent(out[j])]
	})
	return out
}

// activeSince 活跃实例窗口的起始时间戳。
func activeSince() uint {
	return util.ToUint(time.Now().Unix() - activeWindow)
}

// startOfDay 当天零点（统计端本地时区）。
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// normalizeLimit 条数兜底与上限（防一次查询拉全表）。
func normalizeLimit(limit, fallback int) int {
	if limit <= 0 {
		return fallback
	}
	if limit > 100 {
		return 100
	}
	return limit
}
