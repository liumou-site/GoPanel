// dns_check.go 自定义 DNS 连通性检测。
//
// 对每个待测服务器发起真实 DNS 查询（A 记录），统计耗时并返回解析结果，
// 供管理后台「系统设置 → 自定义 DNS」页在保存前验证服务器可用性；
// 未指定服务器（关闭自定义 DNS）时使用系统默认 DNS 解析自检。
package settings

import (
	"context"
	"net"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// defaultTestDomain 默认检测域名（可被请求体覆盖）。
const defaultTestDomain = `www.baidu.com`

// dnsCheckTimeout 单次查询超时。
const dnsCheckTimeout = 3 * time.Second

// DnsCheckServers 检测 DNS 连通性：
//   - servers 非空时逐个强制查询指定 IPv4 服务器；
//   - servers 为空时使用系统默认 DNS 解析（对应「关闭自定义 DNS」场景）。
//
// 返回按请求顺序排列的结果；服务器地址非法时直接返回错误。
func DnsCheckServers(servers []string, domain string) (*settingsdata.TestResponse, error) {
	clean, err := NormalizeServers(servers)
	if err != nil {
		return nil, err
	}
	if domain = strings.TrimSpace(domain); strings.Compare(domain, ``) == 0 {
		domain = defaultTestDomain
	}
	resp := &settingsdata.TestResponse{Domain: domain, Results: make([]settingsdata.TestResult, 0, len(clean))}
	if len(clean) == 0 {
		// 未指定服务器：走系统默认 DNS 解析
		resp.Results = append(resp.Results, checkDefaultResolver(domain))
		return resp, nil
	}
	for _, server := range clean {
		resp.Results = append(resp.Results, checkOneServer(server, domain))
	}
	return resp, nil
}

// checkDefaultResolver 使用系统默认 DNS 解析目标域名。
func checkDefaultResolver(domain string) settingsdata.TestResult {
	result := settingsdata.TestResult{Server: `系统默认 DNS`, Answers: []string{}}
	ctx, cancel := context.WithTimeout(context.Background(), dnsCheckTimeout)
	defer cancel()
	start := time.Now()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, domain)
	result.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	return fillAnswers(result, addrs)
}

// checkOneServer 对单个服务器执行 DNS 查询并组装结果。
func checkOneServer(server, domain string) settingsdata.TestResult {
	result := settingsdata.TestResult{Server: server, Answers: []string{}}
	ctx, cancel := context.WithTimeout(context.Background(), dnsCheckTimeout)
	defer cancel()
	// PreferGo 走纯 Go 解析器，Dial 强制将查询发往指定服务器:53
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: dnsCheckTimeout}
			return d.DialContext(ctx, network, net.JoinHostPort(server, `53`))
		},
	}
	start := time.Now()
	addrs, err := resolver.LookupIPAddr(ctx, domain)
	result.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	return fillAnswers(result, addrs)
}

// fillAnswers 提取解析结果 IP 并标记成功。
func fillAnswers(result settingsdata.TestResult, addrs []net.IPAddr) settingsdata.TestResult {
	if len(addrs) == 0 {
		result.Error = `未返回任何解析记录`
		return result
	}
	for _, addr := range addrs {
		if ip := addr.IP; ip != nil {
			result.Answers = append(result.Answers, ip.String())
		}
	}
	result.OK = true
	return result
}
