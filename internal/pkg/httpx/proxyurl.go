// proxyurl.go 代理地址的校验与解析（httpx 与 settings 服务共用的唯一口径）。
package httpx

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// MaxProxyAddressLen 代理地址允许的最大长度
const MaxProxyAddressLen = 200

// allowedProxySchemes 代理地址支持的协议（Go 的 Transport.Proxy 原生支持这三种）。
var allowedProxySchemes = map[string]bool{
	`http`:   true,
	`https`:  true,
	`socks5`: true,
}

// ParseProxyURL 校验并解析代理地址，支持 http:// / https:// / socks5://
// （可带 user:pass@ 鉴权）；缺协议时自动补 http://。socks5h:// 视同 socks5://
// ——Go 的代理请求（CONNECT / 绝对 URI）本就由代理端解析目标主机名。
func ParseProxyURL(raw string) (*url.URL, error) {
	addr := strings.TrimSpace(raw)
	if strings.Compare(addr, ``) == 0 {
		return nil, errors.New(`代理地址为空`)
	}
	if len(addr) > MaxProxyAddressLen {
		return nil, fmt.Errorf(`代理地址过长（最多 %d 字符）`, MaxProxyAddressLen)
	}
	if strings.ContainsAny(addr, "\n\r\t\v\f") {
		return nil, errors.New(`代理地址不能包含空白或控制字符`)
	}
	u, err := url.Parse(normalizeProxyScheme(addr))
	if err != nil || strings.Compare(u.Host, ``) == 0 {
		return nil, errors.New(`代理地址无效（如 http://127.0.0.1:7890 或 socks5://127.0.0.1:7890）`)
	}
	if !allowedProxySchemes[u.Scheme] {
		return nil, fmt.Errorf(`不支持的代理协议 %q（仅支持 http / https / socks5）`, u.Scheme)
	}
	if strings.Compare(u.Path, ``) != 0 && strings.Compare(u.Path, `/`) != 0 {
		return nil, errors.New(`代理地址不要携带路径`)
	}
	return u, nil
}

// normalizeProxyScheme 归一地址：补全缺失的协议前缀、socks5h 归一为 socks5。
func normalizeProxyScheme(addr string) string {
	lower := strings.ToLower(addr)
	if strings.HasPrefix(lower, `socks5h://`) {
		return `socks5://` + addr[len(`socks5h://`):]
	}
	if strings.Contains(addr, `://`) {
		return addr
	}
	return `http://` + addr
}

// CurrentProxyURL 当前生效代理地址原文（未启用返回空串）。供只接受字符串
// 代理字段的云厂商 SDK（阿里 / 腾讯）在构造客户端时读取。
func CurrentProxyURL() string {
	_ = currentProxy()
	proxyMu.RLock()
	defer proxyMu.RUnlock()
	return proxyRaw
}

// CurrentProxy 当前生效代理的解析结果（未启用返回 nil）。供需要逐字段读取
// 代理信息的 SDK（华为云 Proxy{Schema,Host,Port,Username,Password}）使用。
func CurrentProxy() *url.URL { return currentProxy() }
