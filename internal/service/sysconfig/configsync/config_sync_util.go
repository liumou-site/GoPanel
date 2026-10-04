// config_sync_util.go 站点渲染 / 导出的共用工具函数。
package configsync

import (
	"strconv"
	"strings"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"

	proxyrepo "cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	upsvc "cnb.cool/liumou.site/GoPanel/internal/service/upstream"
)

// proxyDials 取代理绑定上游的 dial 汇总（统一出口，无兼容回退分支）
func (s *ConfigSyncService) proxyDials(proxyUuid string) ([]string, error) {
	binds, err := proxyrepo.NewBind().ListByProxy(proxyUuid)
	if err != nil {
		return nil, err
	}
	if len(binds) == 0 {
		return []string{}, nil
	}
	uuids := make([]string, 0, len(binds))
	for _, b := range binds {
		uuids = append(uuids, b.UpstreamUuid)
	}
	dialMap, err := upsvc.New().DialDetails(uuids)
	if err != nil {
		return nil, err
	}
	dials := []string{}
	for _, b := range binds {
		if detail, ok := dialMap[b.UpstreamUuid]; ok {
			dials = append(dials, detail.Dials...)
		}
	}
	return dials, nil
}

// proxyStatusOf 代理生效状态（渲染与导出指纹共用）
func proxyStatusOf(proxy *proxydata.ReverseProxy) string {
	if proxy.Status == `` {
		return `enabled`
	}
	return proxy.Status
}

// caddyLoadBalancePolicy 将面板的负载均衡策略映射为 Caddyfile 的 lb_policy 参数
func caddyLoadBalancePolicy(loadBalance string) string {
	switch loadBalance {
	case `ip_hash`:
		return ` {
		lb_policy ip_hash
	}`
	case `least_conn`:
		return ` {
		lb_policy least_conn
	}`
	case `random`:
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
	if listen == `` {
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
