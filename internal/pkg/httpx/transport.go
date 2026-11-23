// transport.go 共享 Transport 与客户端构建（出站请求的统一入口）。
package httpx

import (
	"net/http"
	"net/url"
	"time"
)

// base 共享的代理感知 Transport：包初始化即构造完成（克隆 DefaultTransport，
// Proxy 换成动态函数；配置读取发生在每次请求时，与构造时机无关）。
var base = newBaseTransport()

func newBaseTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = proxyFunc
	return tr
}

// Base 共享的代理感知 RoundTripper。所有出站请求共用这一个 Transport——
// Proxy 每次请求读取当前代理配置（保存设置后下一个请求即生效），
// 连接池由 Invalidate 统一回收。
func Base() http.RoundTripper { return base }

// proxyFunc 每请求解析代理：已启用且地址合法 → 代理 URL；未启用 → 回退
// 环境变量行为，与 DefaultTransport 一致。
func proxyFunc(req *http.Request) (*url.URL, error) {
	if u := currentProxy(); u != nil {
		return u, nil
	}
	return http.ProxyFromEnvironment(req)
}

// Client 代理感知的出站客户端；timeout<=0 表示不设整体超时（由 ctx 控制）。
func Client(timeout time.Duration) *http.Client {
	return &http.Client{Transport: Base(), Timeout: timeout}
}

// DefaultClient 无整体超时的共享出站客户端：http.DefaultClient 的代理版，
// 供原先用 DefaultClient、由 ctx 控制超时的调用点替换。
func DefaultClient() *http.Client { return Client(0) }
