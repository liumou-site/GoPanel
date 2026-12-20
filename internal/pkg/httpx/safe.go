// safe.go 面向用户可配置外部地址的 SSRF 安全出站客户端。
//
// 与普通 Client 的区别：请求发出前解析目标主机全部 IP，拒绝环回、私网、
// 链路本地、云元数据、未指定与组播地址；建立连接时再按解析后的 IP 复核一次，
// 降低 DNS 重绑定绕过；重定向同样逐跳校验并限制次数。
package httpx

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"
)

// SafeClient 构造 SSRF 防护客户端；timeout<=0 表示不设整体超时（由 ctx 控制）。
func SafeClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: &safeRoundTripper{next: newSafeTransport()},
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf(`重定向次数过多`)
			}
			return validatePublicURL(req.Context(), req.URL)
		},
	}
}

type safeRoundTripper struct {
	next http.RoundTripper
}

func (t *safeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := validatePublicURL(req.Context(), req.URL); err != nil {
		return nil, err
	}
	return t.next.RoundTrip(req)
}

func newSafeTransport() *http.Transport {
	tr := base.Clone()
	tr.DialContext = (&net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   denyPrivateControl,
	}).DialContext
	return tr
}

// validatePublicURL 校验 URL 协议、主机及 DNS 解析结果均为公网地址。
func validatePublicURL(ctx context.Context, u *url.URL) error {
	if u == nil {
		return fmt.Errorf(`请求地址为空`)
	}
	if u.Scheme != `http` && u.Scheme != `https` {
		return fmt.Errorf(`仅支持 http(s) 地址`)
	}
	host := u.Hostname()
	if host == `` {
		return fmt.Errorf(`请求地址缺少主机`)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf(`目标主机解析失败`)
	}
	for _, item := range ips {
		if !isPublicIP(item.IP) {
			return fmt.Errorf(`禁止访问内网、回环或链路本地地址`)
		}
	}
	return nil
}

// denyPrivateControl 在连接建立前按实际目标 IP 再拦截私网地址（控制 socket 参数）。
func denyPrivateControl(network, address string, c syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf(`目标地址非法: %w`, err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !isPublicIP(ip) {
		return fmt.Errorf(`禁止连接内网、回环或链路本地地址`)
	}
	var controlErr error
	if err := c.Control(func(fd uintptr) {
		// 连接已经由 Dialer 解析到目标 IP，此处只需复核地址本身。
	}); err != nil {
		return err
	}
	return controlErr
}

// isPublicIP 判断 IP 是否为可公开访问地址。
func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
		// 100.64.0.0/10 运营商级 NAT
		if ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127 {
			return false
		}
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return false
	}
	return true
}
