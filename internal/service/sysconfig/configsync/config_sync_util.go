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

// proxyRuntime 生成渲染用站点副本，并把负载均衡策略从上游组投影过来。
//
// 职责边界：负载均衡由上游组统一管理，网站只引用 upstream_uuid，不再
// 各自配置策略。数据库仍保留 reverse_proxy.load_balance 历史字段以兼容
// 旧数据，但渲染时一律以所绑定上游组的策略为准；未绑定上游时保留原值
// （仅用于旧站点的回退渲染，新建/编辑已被后端校验拦截）。
func (s *ConfigSyncService) proxyRuntime(proxy *proxydata.ReverseProxy) (*proxydata.ReverseProxy, []string, error) {
	if strings.Compare(proxy.UpstreamUuid, ``) == 0 {
		return proxy, []string{}, nil
	}
	dialMap, err := upsvc.New().DialDetails([]string{proxy.UpstreamUuid})
	if err != nil {
		return nil, nil, err
	}
	runtimeProxy := *proxy
	dials := []string{}
	if detail, ok := dialMap[proxy.UpstreamUuid]; ok && detail != nil {
		dials = append(dials, detail.Dials...)
		if len(detail.LoadBalance) > 0 {
			runtimeProxy.LoadBalance = detail.LoadBalance
		}
	}
	if len(runtimeProxy.LoadBalance) == 0 {
		runtimeProxy.LoadBalance = proxydata.LoadBalanceRoundRobin
	}
	return &runtimeProxy, dials, nil
}

// reverseDialsOrFallback 反向代理的 dial 列表：仅「历史未绑定上游」的站点
// 回退为本机监听端口。已绑定上游但组内没有启用节点时保持空列表，让渲染/检查
// 明确失败，避免静默把流量转发回网关自身（负载均衡与节点职责已归上游组）。
func reverseDialsOrFallback(proxy *proxydata.ReverseProxy, dials []string) []string {
	if len(dials) > 0 {
		return dials
	}
	if strings.Compare(proxy.UpstreamUuid, ``) != 0 {
		return []string{}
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
