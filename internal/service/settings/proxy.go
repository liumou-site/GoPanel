// proxy.go 代理地址设置：持久化于 KV（system.http_proxy）+ 校验 + 连通性测试。
//
// 本文件只负责配置的读写与校验；出站请求侧的解析与缓存由 internal/pkg/httpx
// 自持（保存成功后经 httpx.Invalidate 刷新，下一个请求即按新配置生效）。
package settings

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	proxyKVKey  = `system.http_proxy`
	proxyKVType = `system`
)

var (
	proxyMu     sync.RWMutex
	proxyCache  *settingsdata.ProxySettings
	proxyLoaded bool
)

// defaultProxySettings 默认配置：未启用代理（地址保留给显式关闭的场景）。
func defaultProxySettings() *settingsdata.ProxySettings {
	return &settingsdata.ProxySettings{}
}

// ProxyGet 读取代理配置（未加载时从 KV 载入，数据库不可用时回退默认值）。
func ProxyGet() settingsdata.ProxySettings {
	proxyMu.RLock()
	cached, loaded := proxyCache, proxyLoaded
	proxyMu.RUnlock()
	if loaded && cached != nil {
		return *cached
	}
	proxyMu.Lock()
	defer proxyMu.Unlock()
	if proxyLoaded {
		if proxyCache != nil {
			return *proxyCache
		}
		return *defaultProxySettings()
	}
	proxyCache = loadProxySettings()
	proxyLoaded = true
	return *proxyCache
}

// loadProxySettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadProxySettings() *settingsdata.ProxySettings {
	raw, ok, err := kvrepo.New().GetValue(proxyKVType, proxyKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultProxySettings()
	}
	cfg := defaultProxySettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultProxySettings()
	}
	return cfg
}

// ProxySave 保存代理设置并刷新 httpx 缓存。启用时地址必填且通过校验；
// 关闭时保留原地址不清空，便于再次启用。
func ProxySave(enabled bool, raw string) (settingsdata.ProxySettings, error) {
	addr := strings.TrimSpace(raw)
	if enabled {
		if strings.Compare(addr, ``) == 0 {
			return settingsdata.ProxySettings{}, errors.New(`启用代理时必须填写代理地址`)
		}
		if _, err := httpx.ParseProxyURL(addr); err != nil {
			return settingsdata.ProxySettings{}, err
		}
	}
	cfg := defaultProxySettings()
	cfg.Enabled = enabled
	cfg.Address = addr
	cfg.UpdatedAt = time.Now().Unix()
	data, err := json.Marshal(cfg)
	if err != nil {
		return settingsdata.ProxySettings{}, err
	}
	if err = kvrepo.New().SetValue(proxyKVType, proxyKVKey, string(data), `json`); err != nil {
		return settingsdata.ProxySettings{}, err
	}
	proxyMu.Lock()
	proxyCache = cfg
	proxyLoaded = true
	proxyMu.Unlock()
	httpx.Invalidate()
	return *cfg, nil
}

// ProxyTest 代理连通性测试：优先测请求里的地址（保存前即可测试），
// 留空则测已保存且启用的配置；都没有时报「未配置」。
func ProxyTest(req *settingsdata.ProxyTestRequest) settingsdata.ProxyTestResult {
	addr := strings.TrimSpace(req.Address)
	if strings.Compare(addr, ``) == 0 {
		if cfg := ProxyGet(); cfg.Enabled {
			addr = strings.TrimSpace(cfg.Address)
		}
	}
	result := settingsdata.ProxyTestResult{Proxy: addr}
	if strings.Compare(addr, ``) == 0 {
		result.Error = `未配置代理地址`
		return result
	}
	if _, err := httpx.ParseProxyURL(addr); err != nil {
		result.Error = err.Error()
		return result
	}
	target := strings.TrimSpace(req.Target)
	status, latency, terr := httpx.ProxyTest(addr, target, httpx.DefaultTestTimeout)
	result.Target, result.Status, result.LatencyMs = target, status, latency.Milliseconds()
	if terr != nil {
		result.Error = terr.Error()
		return result
	}
	result.Success = true
	return result
}
