// mirror_sources.go 镜像加速源：自动获取可用加速地址 + 仅改 registry-mirrors 的系统加速。
//
// 数据来源 status.anye.xyz/status/hub 提供社区维护的可用 Docker Hub 镜像加速
// 地址列表（含名称 / 标签 / 可用性 / 最近检测时间），面板据此给用户两个落点：
//
//   - 面板加速：写入 settings/docker 的镜像站（KV system.docker_image_mirror），
//     面板发起的拉取自动拼接，改完立即生效，不动 Docker 守护进程；
//   - 系统加速：写入 daemon.json 的 registry-mirrors 并重启 Docker 生效。
//
// 系统加速不能走 UpdateDaemonConfig：它的合并写入会对 iptables / live-restore
// 等布尔字段无条件落零值，只改 registry-mirrors 必须用这里专用的小写路径。
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"

	"go.uber.org/zap"
)

const (
	// mirrorSourcesURL 加速源数据 API（带浏览器头拉取，防简单反爬）
	mirrorSourcesURL = `https://status.anye.xyz/status/hub`
	// mirrorSourcesSiteURL 数据来源官网（前端展示跳转入口，查看完整可用性列表）
	mirrorSourcesSiteURL = `https://status.anye.xyz`
	// mirrorSourcesKVKey 加速源缓存（含获取时间）的 KV 键
	mirrorSourcesKVKey = `system.docker_mirror_sources`
	// mirrorSourcesTTL 缓存有效期：10 分钟内复用，避免每次打开页面都请求上游
	mirrorSourcesTTL = 10 * time.Minute
	// mirrorSourcesFetchTimeout 单次拉取超时
	mirrorSourcesFetchTimeout = 15 * time.Second
)

// MirrorSourceTag 加速源的标签（如「CloudFlare」「需登陆」）。
type MirrorSourceTag struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// MirrorSource 单个可用镜像加速源（来自 status.anye.xyz）。
type MirrorSource struct {
	Name       string            `json:"name"`       // 名称（如「毫秒镜像（免费版）」）
	URL        string            `json:"url"`        // 完整地址（如 https://docker.1ms.run）
	Tags       []MirrorSourceTag `json:"tags"`       // 标签列表
	Access     string            `json:"access"`     // public / private / login
	Selectable bool              `json:"selectable"` // 是否允许被选用（官方源不可选）
	Official   bool              `json:"official"`   // 是否为 Docker Hub 官方源
	Status     string            `json:"status"`     // online / offline（上游最近一次检测）
	LastCheck  string            `json:"lastCheck"`  // 上游最近检测时间（文本，API 驼峰字段）
}

// mirrorSourcesPayload 加速源 API 的包装响应结构（旧版结构）。
//
// 上游目前直接返回数组，这里保留 value+Count 的兼容解析：
// 上游接口在页面与直连两种场景下结构并不稳定，两种都认。
type mirrorSourcesPayload struct {
	Value []MirrorSource `json:"value"`
	Count int            `json:"Count"`
}

// MirrorSourcesResult 加速源查询结果（含获取时间，0 表示从未获取成功）。
type MirrorSourcesResult struct {
	Items     []MirrorSource `json:"items"`
	FetchedAt int64          `json:"fetched_at"`
	// SourceURL 数据来源官网地址（前端展示跳转入口，如 https://status.anye.xyz）
	SourceURL string `json:"source_url"`
	// UpstreamURL 本次数据的来源地址（原始请求目标）
	UpstreamURL string `json:"upstream_url"`
	// UpstreamStatus 上游 HTTP 状态码（0 = 未拿到响应）
	UpstreamStatus int `json:"upstream_status"`
	// RawResponse 上游响应原文（截断后，前端「原始响应」里展示）
	RawResponse string `json:"raw_response"`
	// RawError 失败时的原始错误原文（请求失败 / HTTP 非 200 / 解析失败 / 为空）
	RawError string `json:"raw_error"`
	// FromCache 本次是否取自 KV 缓存（缓存回退时 RawError 说明上次失败原因）
	FromCache bool `json:"from_cache"`
}

// mirrorSourcesRawLimit 原始响应在接口里保留的最大字符数：够看出结构与报错，
// 又不至于把一个 25 条的大 JSON 整个塞进页面（日志 / 弹窗里只读得下开头）。
const mirrorSourcesRawLimit = 2000

// clipRaw 截断原始响应，保留开头与结尾 —— 报错通常落在尾部（如 HTML 错误页
// 的 </body>），结构问题则看开头（`[` 还是 `{`）。
func clipRaw(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) <= mirrorSourcesRawLimit {
		return raw
	}
	head := mirrorSourcesRawLimit * 2 / 3
	tail := mirrorSourcesRawLimit - head
	return raw[:head] + "\n…（已截断）…\n" + raw[len(raw)-tail:]
}

// mirrorSourcesCache 落 KV 的缓存结构。
type mirrorSourcesCache struct {
	FetchedAt int64          `json:"fetched_at"`
	Items     []MirrorSource `json:"items"`
}

// onlineMirrorSources 仅保留最近检测在线的加速源（status≈online）。
//
// 接口只下发展示可用源，离线源不允许被一键应用；解析与 KV 缓存仍保留全量
// （原始响应区与缓存扩展需要），过滤仅在出口裁剪，避免重复请求上游。
// status 比对做一次去空格 + 大小写无关归一，规避上游偶发的空格 / 大小写差异误判。
func onlineMirrorSources(items []MirrorSource) []MirrorSource {
	out := make([]MirrorSource, 0, len(items))
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it.Status), "online") {
			out = append(out, it)
		}
	}
	return out
}

// FetchMirrorSources 获取镜像加速源列表。
//
// force=false 时优先返回未过期的 KV 缓存（命中即免请求上游）；force=true
// 强制拉取并刷新缓存。拉取失败且无可用缓存时返回错误（前端提示稍后重试）。
//
// 返回结构里始终带上游原始响应与原始错误（见 MirrorSourcesResult）：无论成功
// 还是失败，用户都能看到「上游到底回了什么」，而不是只看一句面板的结论。
func (s *Service) FetchMirrorSources(force bool) (*MirrorSourcesResult, error) {
	if !force {
		if cached, ok := s.readMirrorSourcesCache(); ok && time.Now().Unix()-cached.FetchedAt < int64(mirrorSourcesTTL.Seconds()) {
			return &MirrorSourcesResult{
				Items:     onlineMirrorSources(cached.Items),
				FetchedAt: cached.FetchedAt,
				SourceURL: mirrorSourcesSiteURL, UpstreamURL: mirrorSourcesURL,
				FromCache: true,
			}, nil
		}
	}
	fetch := fetchMirrorSourcesRemote()
	result := &MirrorSourcesResult{
		SourceURL:      mirrorSourcesSiteURL,
		UpstreamURL:    mirrorSourcesURL,
		UpstreamStatus: fetch.Status,
		RawResponse:    clipRaw(fetch.Body),
	}
	if fetch.Err != nil {
		result.RawError = fetch.Err.Error()
		// 上游不可达时回退缓存：旧数据好过没数据，且不阻塞页面打开；
		// 原始错误一并带出，用户清楚「这些是旧数据、以及为什么没刷新」
		if cached, ok := s.readMirrorSourcesCache(); ok {
			result.Items = onlineMirrorSources(cached.Items)
			result.FetchedAt = cached.FetchedAt
			result.FromCache = true
			return result, nil
		}
		return result, fetch.Err
	}
	cache := &mirrorSourcesCache{FetchedAt: time.Now().Unix(), Items: fetch.Items}
	if err := s.writeMirrorSourcesCache(cache); err != nil {
		// 缓存写失败不阻断本次返回（下次再试）
		logger.Warn(`镜像加速源缓存写失败`, zap.Error(err))
	}
	result.Items = onlineMirrorSources(fetch.Items)
	result.FetchedAt = cache.FetchedAt
	return result, nil
}

// mirrorSourcesFetch 一次上游请求的全部原始产物：状态码与响应正文都要
// 原样留给上层，失败时也不例外 —— 解析失败时正文本身就是最好的报错。
type mirrorSourcesFetch struct {
	Items  []MirrorSource
	Status int
	Body   string
	Err    error
}

// fetchMirrorSourcesRemote 直接请求上游 API 并解析（不经过任何缓存）。
func fetchMirrorSourcesRemote() mirrorSourcesFetch {
	ctx, cancel := context.WithTimeout(context.Background(), mirrorSourcesFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mirrorSourcesURL, nil)
	if err != nil {
		return mirrorSourcesFetch{Err: fmt.Errorf(`构造加速源请求失败: %w`, err)}
	}
	// 浏览器同源请求头：上游按页面访问场景提供服务，缺失时可能返回空数据
	req.Header.Set(`accept`, `application/json`)
	req.Header.Set(`referer`, `https://status.anye.xyz/`)
	req.Header.Set(`user-agent`, `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36`)
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil || resp == nil {
		return mirrorSourcesFetch{Err: fmt.Errorf(`拉取镜像加速源失败: %w`, err)}
	}
	defer func() { _ = resp.Body.Close() }()
	out := mirrorSourcesFetch{Status: resp.StatusCode}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	out.Body = string(body)
	if err != nil {
		out.Err = fmt.Errorf(`读取加速源响应失败: %w`, err)
		return out
	}
	if resp.StatusCode != http.StatusOK {
		out.Err = fmt.Errorf(`拉取镜像加速源失败: HTTP %d`, resp.StatusCode)
		return out
	}
	out.Items, out.Err = parseMirrorSourcesPayload(body)
	return out
}

// parseMirrorSourcesPayload 解析加速源 API 的 JSON 响应。
//
// 兼容两种结构：直接数组（上游当前形态）与 {value, Count} 包装（旧版）。
func parseMirrorSourcesPayload(body []byte) ([]MirrorSource, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf(`加速源响应为空`)
	}
	// 直接数组：上游 status.anye.xyz/status/hub 现在的返回形态
	if trimmed[0] == '[' {
		var items []MirrorSource
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf(`解析加速源响应失败: %w`, err)
		}
		if len(items) == 0 {
			return nil, fmt.Errorf(`加速源响应为空`)
		}
		return items, nil
	}
	// 包装对象：兼容旧版 value + Count
	var payload mirrorSourcesPayload
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return nil, fmt.Errorf(`解析加速源响应失败: %w`, err)
	}
	if len(payload.Value) == 0 {
		return nil, fmt.Errorf(`加速源响应为空`)
	}
	return payload.Value, nil
}

// readMirrorSourcesCache 读 KV 缓存；无记录 / 解析失败返回 ok=false。
func (s *Service) readMirrorSourcesCache() (*mirrorSourcesCache, bool) {
	raw, ok, err := kvrepo.New().GetValue(`system`, mirrorSourcesKVKey)
	if err != nil || !ok || strings.TrimSpace(raw) == `` {
		return nil, false
	}
	cached := &mirrorSourcesCache{}
	if jerr := json.Unmarshal([]byte(raw), cached); jerr != nil || len(cached.Items) == 0 {
		return nil, false
	}
	return cached, true
}

// writeMirrorSourcesCache 写 KV 缓存。
func (s *Service) writeMirrorSourcesCache(cache *mirrorSourcesCache) error {
	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	return kvrepo.New().SetValue(`system`, mirrorSourcesKVKey, string(data), `json`)
}

// AutoMirrorSite 面板加速未配置镜像站时的兜底加速站点：加速源 KV 缓存里首个
// 「在线 + 可选 + 公开」的源，返回主机[:端口]（协议与路径已去掉，可直接拼镜像
// 引用或加 https:// 当接口基址）。只读缓存、不请求上游——tag 查询不能为了挑
// 一个站点再等一次网络超时；没有可用缓存时返回空串，调用方按直连处理。
//
// 用途：应用商店的 Docker Hub tag 查询默认走加速站点（国内直连 registry-1
// .docker.io 超时），用户没在「镜像加速」页应用过面板加速时也能开箱取到 tag。
func AutoMirrorSite() string {
	raw, ok, err := kvrepo.New().GetValue(`system`, mirrorSourcesKVKey)
	if err != nil || !ok || strings.TrimSpace(raw) == `` {
		return ``
	}
	cached := &mirrorSourcesCache{}
	if jerr := json.Unmarshal([]byte(raw), cached); jerr != nil {
		return ``
	}
	return autoMirrorSiteFrom(cached.Items)
}

// autoMirrorSiteFrom 从加速源列表挑首个可匿名查询的加速站点（纯函数，便于单测）：
// 官方源（Selectable=false）与需登录的源（access!=public）跳过，返回主机[:端口]。
func autoMirrorSiteFrom(items []MirrorSource) string {
	for _, it := range onlineMirrorSources(items) {
		// 官方源不可选（onlineMirrorSources 已过滤离线），需登录的源匿名查不了 tags
		if !it.Selectable || it.Official {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(it.Access), `public`) {
			continue
		}
		if host := mirrorRefHost(it.URL); host != `` {
			return host
		}
	}
	return ``
}

// UpdateRegistryMirrors 仅更新 daemon.json 的 registry-mirrors（系统加速），
// 不触碰 iptables / live-restore 等其他字段。list 为空表示清除镜像加速。
func (s *Service) UpdateRegistryMirrors(list []string) error {
	normalized, err := validateRegistryMirrors(list)
	if err != nil {
		return err
	}
	path := daemonJSONPath()
	// #nosec G304 -- 路径为固定的 daemon.json 常量路径
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	merged := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &merged)
	}
	if len(normalized) > 0 {
		merged[`registry-mirrors`] = normalized
	} else {
		delete(merged, `registry-mirrors`)
	}
	out, err := json.MarshalIndent(merged, ``, `  `)
	if err != nil {
		return fmt.Errorf(`序列化 daemon.json 失败: %w`, err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return fmt.Errorf(`写入 daemon.json 失败: %w`, err)
	}
	return nil
}
