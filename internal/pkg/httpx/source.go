// Package httpx 代理感知的出站 HTTP 客户端构建器。
//
// 面板「代理地址」设置（KV system.http_proxy，读写见 service/settings/proxy.go）
// 的统一消费入口：各服务的出站请求经 Client / DefaultClient / Base 构造，
// Transport 的 Proxy 函数**每次请求**动态读取当前配置——保存设置后下一个
// 请求即生效，无需重建任何 client。
//
// 生效范围（接入点清单见各调用方）：升级检查/下载、应用商店、AI 对话/平台、
// Docker registry 探测、镜像源列表、SSL 证书签发（ACME + 云厂商 DNS SDK）。
// 子节点通信、内网服务、遥测上报刻意不接入，保持直连。
//
// 未配置代理时回退 http.ProxyFromEnvironment，与 http.DefaultTransport 的
// 环境变量行为（HTTP_PROXY / HTTPS_PROXY / NO_PROXY）保持一致。
package httpx

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// ProxyEnvName 未配置 KV 时的回退环境变量（容器部署可免进 UI 配置）。
const ProxyEnvName = `GOPANEL_HTTP_PROXY`

// KV 存储身份（与 service/settings/proxy.go 同键；那边负责写，这边负责读）。
const (
	proxyKVKey  = `system.http_proxy`
	proxyKVType = `system`
)

var (
	proxyMu       sync.RWMutex
	proxyRaw      string   // 当前生效的代理地址原文（"" = 未启用）
	proxyParsed   *url.URL // proxyRaw 的解析结果（raw 非空时非 nil）
	proxyResolved bool     // 是否完成过一次解析（「未配置」也是一种结果）
)

// currentProxy 当前生效代理的解析结果；未启用返回 nil（首次调用时懒加载）。
func currentProxy() *url.URL {
	proxyMu.RLock()
	if proxyResolved {
		u := proxyParsed
		proxyMu.RUnlock()
		return u
	}
	proxyMu.RUnlock()
	proxyMu.Lock()
	defer proxyMu.Unlock()
	if proxyResolved {
		return proxyParsed
	}
	resolveProxyLocked()
	return proxyParsed
}

// resolveProxyLocked 从 KV（回退环境变量）解析代理配置（调用方已持写锁）。
func resolveProxyLocked() {
	proxyRaw, proxyParsed = ``, nil
	if raw := loadRawProxy(); strings.Compare(raw, ``) != 0 {
		if u, err := ParseProxyURL(raw); err == nil {
			proxyRaw, proxyParsed = raw, u
		}
	}
	proxyResolved = true
}

// loadRawProxy 读取代理地址原文：KV 已有记录（含显式禁用）则以 UI 配置为准，
// 无记录时回退环境变量——显式禁用不会意外被环境变量「复活」。
func loadRawProxy() string {
	rawKV, ok, err := kvrepo.New().GetValue(proxyKVType, proxyKVKey)
	if err == nil && ok {
		cfg := settingsdata.ProxySettings{}
		if jerr := json.Unmarshal([]byte(rawKV), &cfg); jerr == nil && cfg.Enabled {
			return strings.TrimSpace(cfg.Address)
		}
		return ``
	}
	return strings.TrimSpace(os.Getenv(ProxyEnvName))
}

// Invalidate 清空配置缓存并回收共享 Transport 的空闲连接：保存设置后调用，
// 下一次请求按新配置重新解析，旧代理的连接池一并释放。
func Invalidate() {
	proxyMu.Lock()
	proxyResolved = false
	proxyRaw, proxyParsed = ``, nil
	proxyMu.Unlock()
	if tr, ok := Base().(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
}
