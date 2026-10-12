// docker_rule.go Docker 自动配置规则识别。
//
// Docker 会在 iptables / nftables 里维护一批规则（DOCKER 链、网桥接口、
// 172.16~31.0.0/16 网段的 NAT 与放行兜底），它们随容器生命周期自行增删：
//   - 访问规则列表：前端强制过滤，避免淹没用户自己的规则；
//   - 规则体检：这里过滤——把 Docker 的宽放行判成「宽放行 / 重复」只是噪音，
//     用户既不该也不能通过面板「修」它们。
package firewall

import (
	"regexp"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// dockerBridgeNetwork Docker 默认网桥与自定义网桥所在网段（172.16.0.0/12 内的 /16）
var dockerBridgeNetwork = regexp.MustCompile(`172\.(1[6-9]|2[0-9]|3[01])\.0\.0/16`)

// isDockerRule 是否 Docker 自动配置的规则。
//
// 判定口径与前端访问规则列表保持一致（zone / target 含 docker、原始文本里出现
// docker0 与 docker_gwbridge 网桥、Docker 网段）。
func isDockerRule(r *firewalldata.Rule) bool {
	if r == nil {
		return false
	}
	if strings.Contains(strings.ToLower(r.Zone), `docker`) {
		return true
	}
	if strings.Contains(strings.ToLower(r.Target), `docker`) {
		return true
	}
	raw := strings.ToLower(r.Raw)
	if strings.Contains(raw, `docker0`) || strings.Contains(raw, `docker_gwbridge`) {
		return true
	}
	return dockerBridgeNetwork.MatchString(raw)
}

// excludeDockerRules 剔除 Docker 自动规则，返回保留的规则与剔除条数
func excludeDockerRules(rules []*firewalldata.Rule) ([]*firewalldata.Rule, int) {
	kept := make([]*firewalldata.Rule, 0, len(rules))
	skipped := 0
	for _, r := range rules {
		if isDockerRule(r) {
			skipped++
			continue
		}
		kept = append(kept, r)
	}
	return kept, skipped
}
