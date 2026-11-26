// runtime.go 容器引擎设置：持久化于 KV（system.docker_runtime）+ 内存缓存。
//
// 默认值来自 config.toml [container_engine]（由启动入口注入），
// 优先级为 DOCKER_HOST 环境变量 > KV 设置 > 配置默认值 > 内置 Docker 默认值。
// 读路径只查内存缓存，不在列表请求里额外探测引擎。
package docker

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/docker"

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
		clean = settingsdata.DefaultDockerEndpoint
	}
	if kind != settingsdata.KindKiri {
		kind = settingsdata.KindDocker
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
	if cfg.Kind != settingsdata.KindKiri {
		cfg.Kind = DetectRuntimeKind(clean)
	}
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
	if endpoint == `` {
		defaults := cloneRuntimeDefaults()
		endpoint, req.Kind = defaults.Endpoint, defaults.Kind
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == `` {
		kind = DetectRuntimeKind(endpoint)
	}
	if kind != settingsdata.KindDocker && kind != settingsdata.KindKiri {
		return RuntimeGet(), fmt.Errorf(`不支持的容器引擎类型：%s`, req.Kind)
	}
	cfg := &settingsdata.RuntimeSettings{Endpoint: endpoint, Kind: kind, UpdatedAt: time.Now().Unix()}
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
	if strings.Contains(strings.ToLower(endpoint), `kiri`) {
		return settingsdata.KindKiri
	}
	return settingsdata.KindDocker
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
