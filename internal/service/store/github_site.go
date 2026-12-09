// github_site.go 自定义加速站点的 CRUD 与统一站点视图聚合。
//
// 内置镜像来自 settings 默认清单、动态节点来自公开节点 API，两者不落库；
// 本文件只把用户手工添加的站点写入 github_accel_site，并把三类来源
// 聚合成前端表格需要的统一视图（健康状态按来源分别取内存缓存 / DB）。
package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"
	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings/store"

	githubsiterepo "cnb.cool/liumou178/GoPanel/internal/repository/githubsite"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"go.uber.org/zap"
)

// siteRepo 站点仓储（进程内共享，仓储本身无状态）。
var siteRepo = githubsiterepo.New()

// AccelSiteView 统一站点视图（内置 / 动态 / 自定义）。
type AccelSiteView struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Prefix      string `json:"prefix"`
	Source      string `json:"source"`
	Enabled     bool   `json:"enabled"`
	Online      string `json:"online"`
	FailCount   int    `json:"fail_count"`
	LastCheckAt uint   `json:"last_check_at"`
	LatencyMS   int64  `json:"latency_ms"`
	Error       string `json:"error,omitempty"`
}

// GithubSiteList 聚合内置 / 动态 / 自定义三类站点视图（表格数据源）。
func GithubSiteList(ctx context.Context) ([]AccelSiteView, error) {
	cfg := settingssvc.GithubAccelGet()
	out := make([]AccelSiteView, 0, 16)
	// 自定义站点：健康状态以 DB 为准（探测离线跳过 / 失败冷却都落库）
	rows, err := siteRepo.List()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, row := range rows {
		seen[row.Prefix] = true
		health := githubSiteHealthOf(row.Prefix)
		out = append(out, AccelSiteView{
			UUID: row.Uuid, Name: row.Name, Prefix: row.Prefix, Source: githubsitedata.SourceCustom,
			Enabled: row.Enabled, Online: row.Online, FailCount: row.FailCount,
			LastCheckAt: row.LastCheckAt, LatencyMS: health.LatencyMS, Error: health.Error,
		})
	}
	// 内置镜像：来自 settings 默认清单，只读展示
	for _, raw := range cfg.Mirrors {
		prefix, ok := settingsstore.NormalizeMirrorPrefix(raw)
		if !ok || seen[prefix] {
			continue
		}
		seen[prefix] = true
		health := githubSiteHealthOf(prefix)
		out = append(out, AccelSiteView{
			Name: githubMirrorName(prefix), Prefix: prefix, Source: githubsitedata.SourceBuiltin,
			Enabled: true, Online: health.Online, FailCount: health.FailCount,
			LastCheckAt: health.LastCheckAt, LatencyMS: health.LatencyMS, Error: health.Error,
		})
	}
	// 动态节点：来自节点 API 的本轮测速缓存，临时存在不落库
	for _, raw := range githubDynamicMirrorPrefixes(ctx, *cfg) {
		prefix, ok := settingsstore.NormalizeMirrorPrefix(raw)
		if !ok || seen[prefix] {
			continue
		}
		seen[prefix] = true
		health := githubSiteHealthOf(prefix)
		out = append(out, AccelSiteView{
			Name: githubMirrorName(prefix), Prefix: prefix, Source: githubsitedata.SourceDynamic,
			Enabled: true, Online: health.Online, FailCount: health.FailCount,
			LastCheckAt: health.LastCheckAt, LatencyMS: health.LatencyMS, Error: health.Error,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if strings.Compare(out[i].Source, out[j].Source) != 0 {
			return githubSiteSourceOrder(out[i].Source) < githubSiteSourceOrder(out[j].Source)
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// githubSiteSourceOrder 视图排序：自定义 > 内置 > 动态。
func githubSiteSourceOrder(source string) int {
	switch source {
	case githubsitedata.SourceCustom:
		return 0
	case githubsitedata.SourceBuiltin:
		return 1
	default:
		return 2
	}
}

// githubSiteAsyncProbeFn 异步探测入口（测试可替换，避免单测依赖外网）。
var githubSiteAsyncProbeFn = CheckSiteAsync

// githubDynamicMirrorPrefixes 读取动态节点列表（API 失败返回空，不阻塞视图）。
func githubDynamicMirrorPrefixes(ctx context.Context, cfg settingsstore.GithubAccelSettings) []string {
	if strings.Compare(strings.TrimSpace(cfg.MirrorAPIURL), ``) == 0 {
		return nil
	}
	items, err := fetchGithubMirrorAPI(ctx, cfg.MirrorAPIURL)
	if err != nil {
		logger.Warn(`读取动态加速节点失败`, zap.String(`api`, cfg.MirrorAPIURL), zap.Error(err))
		return nil
	}
	return items
}

// GithubSiteCreate 新增自定义站点（前缀 https、名称与前缀唯一）。
func GithubSiteCreate(in *githubsitedata.SiteInput) (string, error) {
	prefix, err := normalizeSiteInput(in)
	if err != nil {
		return ``, err
	}
	if err = checkSiteUnique(in.Name, prefix, ``); err != nil {
		return ``, err
	}
	enabled := in.Enabled == nil || *in.Enabled
	m := &githubsitedata.Site{Name: strings.TrimSpace(in.Name), Prefix: prefix, Enabled: enabled}
	m.ApplyDefaults()
	if err = siteRepo.Create(m); err != nil {
		return ``, err
	}
	logger.Info(`自定义 GitHub 加速站点已创建`, zap.String(`name`, m.Name), zap.String(`prefix`, m.Prefix))
	githubSiteAsyncProbeFn(m.Uuid, `新增站点`)
	return m.Uuid, nil
}

// GithubSiteUpdate 编辑自定义站点；前缀变化时重置健康状态。
func GithubSiteUpdate(uuid string, in *githubsitedata.SiteInput) error {
	old, err := siteRepo.GetByUuid(uuid)
	if err != nil {
		return err
	}
	prefix, err := normalizeSiteInput(in)
	if err != nil {
		return err
	}
	if err = checkSiteUnique(in.Name, prefix, uuid); err != nil {
		return err
	}
	enabled := old.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	m := &githubsitedata.Site{
		Id: old.Id, Uuid: uuid, Name: strings.TrimSpace(in.Name), Prefix: prefix, Enabled: enabled,
		Online: old.Online, FailCount: old.FailCount, LastCheckAt: old.LastCheckAt,
		CooldownUntil: old.CooldownUntil, Created: old.Created,
	}
	if strings.Compare(prefix, old.Prefix) != 0 {
		m.Online = githubsitedata.OnlineUnknown
		m.FailCount = 0
		m.CooldownUntil = 0
		githubSiteHealthForget(old.Prefix)
	}
	if err = siteRepo.Update(m); err != nil {
		return err
	}
	if strings.Compare(prefix, old.Prefix) != 0 {
		CheckSiteAsync(uuid, `编辑站点`)
	}
	return nil
}

// GithubSiteDelete 删除自定义站点并清掉对应内存健康状态。
func GithubSiteDelete(uuid string) error {
	old, err := siteRepo.GetByUuid(uuid)
	if err != nil {
		return err
	}
	githubSiteHealthForget(old.Prefix)
	return siteRepo.Delete(uuid)
}

// GithubSiteCheckNow 立即探测单个自定义站点并落库（同步版，供 handler 与创建后异步调用）。
func GithubSiteCheckNow(ctx context.Context, uuid string) error {
	m, err := siteRepo.GetByUuid(uuid)
	if err != nil {
		return err
	}
	probe := probeGithubMirror(ctx, m.Prefix, GithubAccelProbeTarget())
	now := utilNowUnix()
	if probe.Reachable {
		return siteRepo.ResetHealth(uuid, githubsitedata.OnlineOn, now)
	}
	return siteRepo.UpdateHealth(uuid, githubsitedata.OnlineOff, now)
}

// normalizeSiteInput 校验入参并归一化前缀（空 Enabled 视为启用）。
func normalizeSiteInput(in *githubsitedata.SiteInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if strings.Compare(name, ``) == 0 || len(name) > 100 {
		return ``, fmt.Errorf(`站点名称必填且不超过 100 字符`)
	}
	prefix, ok := settingsstore.NormalizeMirrorPrefix(in.Prefix)
	if !ok {
		return ``, fmt.Errorf(`加速前缀需为 https://host[:port]/ 形式`)
	}
	return prefix, nil
}

// checkSiteUnique 名称与前缀的唯一性校验（编辑时排除自身）。
func checkSiteUnique(name, prefix, excludeUUID string) error {
	if existing, err := siteRepo.GetByPrefix(prefix); err == nil && strings.Compare(existing.Uuid, excludeUUID) != 0 {
		return fmt.Errorf(`加速前缀已存在：%s`, prefix)
	} else if err != nil && !errors.Is(err, berrors.ErrNotFound) {
		return err
	}
	rows, err := siteRepo.List()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if strings.Compare(row.Name, name) == 0 && strings.Compare(row.Uuid, excludeUUID) != 0 {
			return fmt.Errorf(`站点名称已存在：%s`, name)
		}
	}
	return nil
}

// utilNowUnix 当前 Unix 秒（统一取值口径，便于测试替换）。
func utilNowUnix() uint { return util.ToUint(time.Now().Unix()) }
