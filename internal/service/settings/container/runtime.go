// runtime.go 容器引擎设置：持久化于 KV（system.docker_runtime）+ 内存缓存。
//
// 默认值来自 config.toml [container_engine]（由启动入口注入），
// 优先级为 DOCKER_HOST 环境变量 > KV 设置 > 配置默认值 > 内置 Docker 默认值。
// 读路径只查内存缓存，不在列表请求里额外探测引擎。
package container

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	runtimeKVKey  = `system.docker_runtime`
	runtimeKVType = `system`
	// maxRuntimeEndpointLen 端点地址允许的最大长度（防误粘贴长文本）。
	maxRuntimeEndpointLen = 300
)

var (
	runtimeMu       sync.RWMutex
	runtimeCache    *settingsdata.RuntimeSettings
	runtimeLoaded   bool
	runtimeDefaults = &settingsdata.RuntimeSettings{
		Endpoint: settingsdata.DefaultDockerEndpoint,
		Kind:     settingsdata.KindDocker,
	}
)

// SetRuntimeDefaults 注入 config.toml 的容器引擎默认值（启动时调用一次）。
// 已加载的 KV 设置优先，不会被这里覆盖。
func SetRuntimeDefaults(endpoint, kind string) {
	clean, err := ValidateRuntimeEndpoint(endpoint)
	if err != nil || clean == `` {
		switch strings.ToLower(strings.TrimSpace(kind)) {
		case settingsdata.KindNerdctl:
			clean = settingsdata.DefaultNerdctlEndpoint
		case settingsdata.KindLXC:
			clean = settingsdata.DefaultLXCEndpoint
		default:
			clean = settingsdata.DefaultDockerEndpoint
		}
	}
	if !isSupportedKind(kind) {
		kind = DetectRuntimeKind(clean)
	}
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	runtimeDefaults = &settingsdata.RuntimeSettings{Endpoint: clean, Kind: kind}
}

// RuntimeGet 读取容器引擎设置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func RuntimeGet() settingsdata.RuntimeSettings {
	runtimeMu.RLock()
	cached, loaded := runtimeCache, runtimeLoaded
	runtimeMu.RUnlock()
	if loaded && cached != nil {
		return *cached
	}
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	if runtimeLoaded {
		if runtimeCache != nil {
			return *runtimeCache
		}
		return *runtimeDefaults
	}
	runtimeCache = loadRuntimeSettings()
	runtimeLoaded = true
	return *runtimeCache
}

// loadRuntimeSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
// 调用方必须持有 runtimeMu 写锁，因此这里用不加锁的 defaultSnapshot。
// 存在 KV 记录即视为用户已显式选择默认引擎（UserSelected=true）。
func loadRuntimeSettings() *settingsdata.RuntimeSettings {
	raw, ok, err := kvrepo.New().GetValue(runtimeKVType, runtimeKVKey)
	if err != nil || !ok || strings.TrimSpace(raw) == `` {
		return defaultSnapshot()
	}
	cfg := defaultSnapshot()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultSnapshot()
	}
	clean, verr := ValidateRuntimeEndpoint(cfg.Endpoint)
	if verr != nil || clean == `` {
		return defaultSnapshot()
	}
	cfg.Endpoint = clean
	if !isSupportedKind(cfg.Kind) {
		cfg.Kind = DetectRuntimeKind(clean)
	}
	cfg.UserSelected = true
	return cfg
}

// cloneRuntimeDefaults 返回默认值的副本（避免调用方改写共享指针）。
func cloneRuntimeDefaults() *settingsdata.RuntimeSettings {
	runtimeMu.RLock()
	defer runtimeMu.RUnlock()
	return defaultSnapshot()
}

// defaultSnapshot 返回默认值的副本；调用方负责加锁。
func defaultSnapshot() *settingsdata.RuntimeSettings {
	out := *runtimeDefaults
	return &out
}

// RuntimeSave 保存容器引擎设置并刷新内存缓存。
func RuntimeSave(req settingsdata.SaveRuntimeRequest) (settingsdata.RuntimeSettings, error) {
	endpoint, err := ValidateRuntimeEndpoint(req.Endpoint)
	if err != nil {
		return RuntimeGet(), err
	}
	switch {
	case endpoint == `` && strings.EqualFold(strings.TrimSpace(req.Kind), settingsdata.KindNerdctl):
		endpoint = settingsdata.DefaultNerdctlEndpoint
	case endpoint == `` && strings.EqualFold(strings.TrimSpace(req.Kind), settingsdata.KindLXC):
		endpoint = settingsdata.DefaultLXCEndpoint
	}
	if endpoint == `` {
		defaults := cloneRuntimeDefaults()
		endpoint, req.Kind = defaults.Endpoint, defaults.Kind
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == `` {
		kind = DetectRuntimeKind(endpoint)
	}
	if !isSupportedKind(kind) {
		return RuntimeGet(), fmt.Errorf(`不支持的容器引擎类型：%s`, req.Kind)
	}
	// Linux 用户态 Kiri 能连通但不能跑容器；保存阶段就拒绝，避免升级后
	// 历史保存值继续把创建 / 导入任务引到一个必然失败的端点。
	if reason := EndpointRestriction(kind, endpoint); reason != `` {
		return RuntimeGet(), fmt.Errorf(`容器引擎不可用：%s`, reason)
	}
	cfg := &settingsdata.RuntimeSettings{Endpoint: endpoint, Kind: kind, UpdatedAt: time.Now().Unix(), UserSelected: true}
	data, err := json.Marshal(cfg)
	if err != nil {
		return RuntimeGet(), err
	}
	if err = kvrepo.New().SetValue(runtimeKVType, runtimeKVKey, string(data), `json`); err != nil {
		return RuntimeGet(), err
	}
	runtimeMu.Lock()
	runtimeCache, runtimeLoaded = cfg, true
	runtimeMu.Unlock()
	return *cfg, nil
}

// DetectRuntimeKind 按端点路径推断引擎类型（自适应自定义 socket 路径）。
func DetectRuntimeKind(endpoint string) string {
	lower := strings.ToLower(endpoint)
	if strings.Contains(lower, `podman`) {
		return settingsdata.KindPodman
	}
	if strings.Contains(lower, `kiri`) {
		return settingsdata.KindKiri
	}
	if strings.Contains(lower, `nerdctl`) {
		return settingsdata.KindNerdctl
	}
	if strings.Contains(lower, `/lxc.sock`) || strings.Contains(lower, `lxcapi`) {
		return settingsdata.KindLXC
	}
	return settingsdata.KindDocker
}

// isSupportedKind 判定引擎类型是否受支持。
func isSupportedKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case settingsdata.KindDocker, settingsdata.KindKiri, settingsdata.KindPodman, settingsdata.KindNerdctl, settingsdata.KindLXC:
		return true
	}
	return false
}

// ValidateRuntimeEndpoint 校验引擎地址；空串表示恢复默认。
// 仅允许 unix:///绝对路径 与 tcp://主机:端口，且不接受任何用户名密码，
// 避免把凭据写进 KV 或日志。
func ValidateRuntimeEndpoint(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == `` {
		return ``, nil
	}
	if len(text) > maxRuntimeEndpointLen {
		return ``, fmt.Errorf(`引擎地址过长（最多 %d 字符）`, maxRuntimeEndpointLen)
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Scheme == `` || parsed.User != nil {
		return ``, fmt.Errorf(`引擎地址不合法（不接受用户名密码）: %s`, text)
	}
	switch parsed.Scheme {
	case `unix`:
		if parsed.Host != `` || !strings.HasPrefix(parsed.Path, `/`) ||
			parsed.RawQuery != `` || parsed.Fragment != `` {
			return ``, fmt.Errorf(`Unix socket 地址需形如 unix:///run/docker.sock: %s`, text)
		}
	case `tcp`:
		if parsed.Path != `` || parsed.RawQuery != `` || parsed.Fragment != `` {
			return ``, fmt.Errorf(`TCP 地址需形如 tcp://127.0.0.1:2375: %s`, text)
		}
		if _, _, serr := net.SplitHostPort(parsed.Host); serr != nil {
			return ``, fmt.Errorf(`TCP 地址缺少端口: %s`, text)
		}
	default:
		return ``, fmt.Errorf(`不支持的引擎地址协议 %q（仅 unix / tcp）`, parsed.Scheme)
	}
	return text, nil
}

// ResetRuntimeCacheForTest 仅供单测重置缓存与默认值。
func ResetRuntimeCacheForTest() {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	runtimeCache, runtimeLoaded = nil, false
	runtimeDefaults = &settingsdata.RuntimeSettings{
		Endpoint: settingsdata.DefaultDockerEndpoint,
		Kind:     settingsdata.KindDocker,
	}
}
