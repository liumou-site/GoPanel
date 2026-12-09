// parseip.go 域名 / IP 混合输入的整理：既支持 DNS 域名也支持 IP 直连站点。
package ssl

import (
	"net"
	"strings"
)

// parseIPs 从域名列表里挑出 IP 字面量（写入证书的 IP SAN）
func parseIPs(domains []string) []net.IP {
	ips := []net.IP{}
	seen := map[string]bool{}
	for _, domain := range domains {
		host := strings.TrimSpace(domain)
		if strings.Compare(host, ``) == 0 {
			continue
		}
		if ip := net.ParseIP(host); ip != nil && !seen[ip.String()] {
			seen[ip.String()] = true
			ips = append(ips, ip)
		}
	}
	return ips
}
