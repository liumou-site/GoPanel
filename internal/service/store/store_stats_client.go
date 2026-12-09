// store_stats_client.go 应用商店 → 统计端的安装次数对接。
//
// 用途：商店页按「安装次数」排序（用户能一眼看出哪个应用最受欢迎）。
// 数据来自统计端（见 service/statistics），商店自己不攒数据：
//   - 安装次数是**全体实例**的口径，不是本机记录，所以只能问统计端；
//   - 统计端不可达时排序静默降级为「按名称」，绝不让商店页打不开。
//
// 缓存：结果在进程内缓存一段时间（商店页会翻页 / 反复筛选，逐次请求统计端
// 既慢又给对方增加压力）；缓存按「标识集合」区分，换一页就换一份。
package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	datashare "cnb.cool/liumou178/GoPanel/internal/service/datashare"

	"go.uber.org/zap"
)

// 统计端查询参数
const (
	// statsQueryTimeout 单次查询超时（统计端不可达时商店页照常显示）
	statsQueryTimeout = 5 * time.Second
	// statsCacheTTL 安装次数缓存有效期（够用且不会让新应用长时间显示 0）
	statsCacheTTL = 5 * time.Minute
	// statsMaxIdents 单次查询携带的应用标识上限（与统计端接口同口径）
	statsMaxIdents = 200
)

// statsCache 安装次数缓存条目。
type statsCache struct {
	key    string           // 标识集合的缓存键
	at     time.Time        // 写入时间
	counts map[string]int64 // 应用标识 → 安装次数
}

var (
	statsMu    sync.Mutex
	statsEntry *statsCache
	statsHTTP  = &http.Client{Timeout: statsQueryTimeout}
	// statsRemote 统计端地址的来源（装配层注入；未注入时退回数据共享设置里的地址）。
	// 注入的理由：面板自己就是统计端时（[statistics] enabled），商店排序应当直接查自己，
	// 而不是绕过网络去问配置里写的官方地址 —— 那会让离线部署的排序永远拿不到数据。
	statsRemote func() string
)

// SetStatsRemote 注入统计端地址来源（启动编排调用；传 nil 恢复默认行为）。
func SetStatsRemote(fn func() string) {
	statsMu.Lock()
	statsRemote = fn
	statsMu.Unlock()
}

// statsRemoteURL 当前应查询的统计端地址（注入优先，其次数据共享设置）。
func statsRemoteURL() string {
	statsMu.Lock()
	fn := statsRemote
	statsMu.Unlock()
	if fn != nil {
		if remote := fn(); strings.Compare(remote, ``) != 0 {
			return remote
		}
	}
	return datashare.RemoteURL()
}

// appInstallCounts 批量取应用安装次数（失败返回空 map，调用方按 0 处理）。
func (s *StoreService) appInstallCounts(idents []string) map[string]int64 {
	keys := normalizeStatIdents(idents)
	if len(keys) == 0 {
		return map[string]int64{}
	}
	cacheKey := strings.Join(keys, `,`)
	if cached := readStatsCache(cacheKey); cached != nil {
		return cached
	}
	counts, err := fetchStatsCounts(keys)
	if err != nil {
		// 统计端不可达属预期（离线 / 内网 / 未部署）：只记 debug，不打扰使用者
		logger.Debug(`查询应用安装次数失败，按 0 排序`, zap.Error(err))
		return map[string]int64{}
	}
	writeStatsCache(cacheKey, counts)
	return counts
}

// viewIdents 取出视图里的应用标识（批量查安装次数用）。
func viewIdents(views []*StoreAppView) []string {
	out := make([]string, 0, len(views))
	for _, view := range views {
		if view != nil && strings.Compare(view.Ident, ``) != 0 {
			out = append(out, view.Ident)
		}
	}
	return out
}

// sortViewsByInstalls 按安装次数稳定排序（次数相同保持上游的「名称」顺序）。
func sortViewsByInstalls(views []*StoreAppView, counts map[string]int64) {
	if len(views) == 0 || len(counts) == 0 {
		return
	}
	sort.SliceStable(views, func(i, j int) bool {
		left := counts[statdata.NormalizeAppIdent(views[i].Ident)]
		right := counts[statdata.NormalizeAppIdent(views[j].Ident)]
		return left > right
	})
}

// fillViewInstalls 把安装次数写进视图（前端卡片展示「N 次安装」）。
func fillViewInstalls(views []*StoreAppView, counts map[string]int64) {
	for _, view := range views {
		if view == nil {
			continue
		}
		view.InstallCount = counts[statdata.NormalizeAppIdent(view.Ident)]
	}
}

// fetchStatsCounts 请求统计端的批量计数接口。
func fetchStatsCounts(keys []string) (map[string]int64, error) {
	base := statsRemoteURL()
	if strings.Compare(base, ``) == 0 {
		return nil, errStatsRemoteMissing
	}
	endpoint := base + `/api/statistics/apps/counts?idents=` + url.QueryEscape(strings.Join(keys, `,`))
	ctx, cancel := context.WithTimeout(context.Background(), statsQueryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := statsHTTP.Do(req)
	if err != nil || resp == nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errStatsBadStatus(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	// 统计端响应为统一信封 {code, data}，data 是「标识 → 次数」
	var env struct {
		Code int              `json:"code"`
		Data map[string]int64 `json:"data"`
	}
	if err = json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Data == nil {
		return map[string]int64{}, nil
	}
	return env.Data, nil
}

// normalizeStatIdents 规范化为统计端的比较口径（小写、去空、去重、限条数）。
func normalizeStatIdents(idents []string) []string {
	out := make([]string, 0, len(idents))
	seen := make(map[string]struct{}, len(idents))
	for _, ident := range idents {
		key := statdata.NormalizeAppIdent(ident)
		if strings.Compare(key, ``) == 0 {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
		if len(out) >= statsMaxIdents {
			break
		}
	}
	return out
}

// readStatsCache 读取有效缓存（过期返回 nil）。
func readStatsCache(key string) map[string]int64 {
	statsMu.Lock()
	defer statsMu.Unlock()
	if statsEntry == nil || strings.Compare(statsEntry.key, key) != 0 {
		return nil
	}
	if time.Since(statsEntry.at) > statsCacheTTL {
		return nil
	}
	return statsEntry.counts
}

// writeStatsCache 写入缓存。
func writeStatsCache(key string, counts map[string]int64) {
	statsMu.Lock()
	statsEntry = &statsCache{key: key, at: time.Now(), counts: counts}
	statsMu.Unlock()
}

// errStatsRemoteMissing 未配置统计端地址（数据共享被清空地址时）。
type statsErr string

// Error 实现 error。
func (e statsErr) Error() string { return string(e) }

// errStatsRemoteMissing 未配置统计端地址。
const errStatsRemoteMissing = statsErr(`未配置统计端地址`)

// errStatsBadStatus 统计端返回非 200。
func errStatsBadStatus(code int) error {
	return statsErr(`统计端返回状态码 ` + http.StatusText(code))
}
