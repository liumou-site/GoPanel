// github_accel.go 应用商店二进制应用的 GitHub 加速设置模型。
package store

import (
	"net/url"
	"strings"
)

const (
	// DefaultGithubAccelEnabled 默认开启；实测最优镜像明显快于直连，失败会回退直连。
	DefaultGithubAccelEnabled = true
	// DefaultMirrorAPIURL 公开 GitHub 加速节点列表接口（纯文本，每行一个前缀）。
	DefaultMirrorAPIURL = `https://proxy-pool.fit2.fun/github`
	// DefaultProbeIntervalMinutes 镜像排名缓存有效期（分钟）。
	DefaultProbeIntervalMinutes = 30
	// DefaultDownloadTimeoutSeconds 单个候选的下载超时（秒）。
	DefaultDownloadTimeoutSeconds = 600
	// MaxGithubAccelMirrors 镜像数量上限，避免探测与回退轮次扩散。
	MaxGithubAccelMirrors = 10
)

// DefaultGithubAccelMirrors 内置镜像前缀（本地完整下载实测见 docs/store/github-accel-benchmark.md）。
var DefaultGithubAccelMirrors = []string{
	`https://ghfast.top/`,
	`https://ghp.fit2.fun/`,
	`https://gh.monlor.com/`,
	`https://gh-proxy.com/`,
}

// GithubAccelSettings GitHub 加速设置（KV system.github_accel）。
type GithubAccelSettings struct {
	Enabled                bool     `json:"enabled"`
	MirrorAPIURL           string   `json:"mirror_api_url"`
	Mirrors                []string `json:"mirrors"`
	ProbeIntervalMinutes   int      `json:"probe_interval_minutes"`
	DownloadTimeoutSeconds int      `json:"download_timeout_seconds"`
	RaceDownload           bool     `json:"race_download"`
	UpdatedAt              int64    `json:"updated_at"`
}

// SaveGithubAccelRequest 保存 GitHub 加速设置的请求体。
type SaveGithubAccelRequest struct {
	Enabled                bool     `json:"enabled"`
	MirrorAPIURL           string   `json:"mirror_api_url"`
	Mirrors                []string `json:"mirrors"`
	ProbeIntervalMinutes   int      `json:"probe_interval_minutes"`
	DownloadTimeoutSeconds int      `json:"download_timeout_seconds"`
	RaceDownload           bool     `json:"race_download"`
}

// MirrorProbeResult 单个加速节点的探测结果。
type MirrorProbeResult struct {
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	LatencyMS int64  `json:"latency_ms"`
	Reachable bool   `json:"reachable"`
	Error     string `json:"error,omitempty"`
}

// DefaultGithubAccelSettings 返回默认设置的副本（避免调用方改写共享切片）。
func DefaultGithubAccelSettings() *GithubAccelSettings {
	return &GithubAccelSettings{
		Enabled:                DefaultGithubAccelEnabled,
		MirrorAPIURL:           DefaultMirrorAPIURL,
		Mirrors:                append([]string(nil), DefaultGithubAccelMirrors...),
		ProbeIntervalMinutes:   DefaultProbeIntervalMinutes,
		DownloadTimeoutSeconds: DefaultDownloadTimeoutSeconds,
	}
}

// NormalizeGithubAccelSettings 归一化脏数据：上限收敛、非法镜像剔除、空列表回退内置清单。
func NormalizeGithubAccelSettings(cfg *GithubAccelSettings) {
	if cfg == nil {
		return
	}
	cfg.MirrorAPIURL = NormalizeMirrorAPIURL(cfg.MirrorAPIURL)
	cfg.Mirrors = NormalizeMirrorPrefixes(cfg.Mirrors)
	if cfg.ProbeIntervalMinutes <= 0 || cfg.ProbeIntervalMinutes > 1440 {
		cfg.ProbeIntervalMinutes = DefaultProbeIntervalMinutes
	}
	if cfg.DownloadTimeoutSeconds < 30 || cfg.DownloadTimeoutSeconds > 1800 {
		cfg.DownloadTimeoutSeconds = DefaultDownloadTimeoutSeconds
	}
}

// NormalizeMirrorAPIURL 只接受 https 且无凭据的节点列表接口；空串表示关闭动态节点。
func NormalizeMirrorAPIURL(raw string) string {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		return ``
	}
	parsed, err := url.Parse(text)
	if err != nil || strings.Compare(parsed.Scheme, `https`) != 0 || parsed.User != nil || strings.Compare(parsed.Host, ``) == 0 ||
		strings.Compare(parsed.RawQuery, ``) != 0 || strings.Compare(parsed.Fragment, ``) != 0 {
		return DefaultMirrorAPIURL
	}
	return text
}

// NormalizeMirrorPrefixes 校验并去重镜像前缀，只接受 https 且无凭据的站点根路径。
func NormalizeMirrorPrefixes(items []string) []string {
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, raw := range items {
		prefix, ok := NormalizeMirrorPrefix(raw)
		if !ok || seen[prefix] {
			continue
		}
		seen[prefix] = true
		out = append(out, prefix)
		if len(out) >= MaxGithubAccelMirrors {
			break
		}
	}
	if len(out) == 0 {
		return append([]string(nil), DefaultGithubAccelMirrors...)
	}
	return out
}

// NormalizeMirrorPrefix 把镜像地址归一为 https://host/ 前缀形式。
func NormalizeMirrorPrefix(raw string) (string, bool) {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		return ``, false
	}
	parsed, err := url.Parse(text)
	if err != nil || strings.Compare(parsed.Scheme, `https`) != 0 || parsed.User != nil || strings.Compare(parsed.Host, ``) == 0 ||
		strings.Compare(parsed.RawQuery, ``) != 0 || strings.Compare(parsed.Fragment, ``) != 0 || strings.Compare(parsed.Path, ``) != 0 && strings.Compare(parsed.Path, `/`) != 0 {
		return ``, false
	}
	return `https://` + parsed.Host + `/`, true
}
