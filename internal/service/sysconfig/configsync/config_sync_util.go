// config_sync_util.go 站点渲染 / 导出的共用工具函数。
package configsync

import (
	"fmt"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	upsvc "cnb.cool/liumou178/GoPanel/internal/service/upstream"
)

// proxyDials 取代理绑定上游的 dial 汇总（统一出口，无兼容回退分支）。
// 单上游模型：站点行自带 upstream_uuid，未绑定时返回空（渲染回退本机端口）。
func (s *ConfigSyncService) proxyDials(proxy *proxydata.ReverseProxy) ([]string, error) {
	if strings.Compare(proxy.UpstreamUuid, ``) == 0 {
		return []string{}, nil
	}
	dialMap, err := upsvc.New().DialDetails([]string{proxy.UpstreamUuid})
	if err != nil {
		return nil, err
	}
	dials := []string{}
	if detail, ok := dialMap[proxy.UpstreamUuid]; ok {
		dials = append(dials, detail.Dials...)
	}
	return dials, nil
}

// reverseDialsOrFallback 反向代理的 dial 列表：站点未绑定上游（dials 为空）时
// 回退为本机监听端口，避免渲染出参数为空的 reverse_proxy / proxy_pass。
// nginx 系渲染（renderNginxReverseSite）与本函数同口径，保证多服务行为一致。
func reverseDialsOrFallback(proxy *proxydata.ReverseProxy, dials []string) []string {
	if len(dials) > 0 {
		return dials
	}
	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	return []string{fmt.Sprintf("127.0.0.1:%d", port)}
}

// proxyStatusOf 代理生效状态（渲染与导出指纹共用）
func proxyStatusOf(proxy *proxydata.ReverseProxy) enum.Status {
	if len(proxy.Status) == 0 {
		return enum.Enabled
	}
	return proxy.Status
}

// caddyLoadBalancePolicy 将面板的负载均衡策略映射为 Caddyfile 的 lb_policy 参数
func caddyLoadBalancePolicy(loadBalance proxydata.LoadBalance) string {
	switch loadBalance {
	case proxydata.LoadBalanceIPHash:
		return ` {
		lb_policy ip_hash
	}`
	case proxydata.LoadBalanceLeastConn:
		return ` {
		lb_policy least_conn
	}`
	case proxydata.LoadBalanceRandom:
		return ` {
		lb_policy random
	}`
	default:
		return ``
	}
}

// listenPortOf 将解析出的 listen（如 ":8080" / "8080" / "127.0.0.1:8080"）归一化为端口号
func listenPortOf(listen string) int {
	listen = strings.TrimSpace(listen)
	if strings.Compare(listen, ``) == 0 {
		return 0
	}
	if i := strings.LastIndex(listen, `:`); i >= 0 {
		listen = listen[i+1:]
	}
	port, err := strconv.Atoi(listen)
	if err != nil || port <= 0 || port > 65535 {
		return 0
	}
	return port
}

// quoteCaddyToken 为可能含空格/特殊字符的 token 加引号
func quoteCaddyToken(token string) string {
	if strings.ContainsAny(token, ` "{}`) {
		return strconv.Quote(token)
	}
	return token
}
