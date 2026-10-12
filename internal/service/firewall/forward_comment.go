// forward_comment.go 转发规则标记（comment）的生成与解析。
//
// comment 形如：gpfwd:tcp-8080-192.168.1.10-80|我的备注，
// 「|」前为规则指纹 token（同一转发的配套规则一致、全局唯一），
// 「|」后为用户备注。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// forwardToken 生成规则指纹（无空格、无特殊字符）。
func forwardToken(opt *firewalldata.PortForwardOption, local bool) string {
	target := strings.TrimSpace(opt.DstIP)
	if local {
		target = `local`
	}
	return strings.ToLower(strings.TrimSpace(opt.Protocol)) + `-` +
		strings.TrimSpace(opt.SrcPort) + `-` + target + `-` + strings.TrimSpace(opt.DstPort)
}

// forwardComment 生成写入规则的完整 comment。
func forwardComment(opt *firewalldata.PortForwardOption, local bool) string {
	comment := forwardMarkPrefix + forwardToken(opt, local)
	if remark := strings.TrimSpace(opt.Remark); remark != `` {
		comment += `|` + remark
	}
	return comment
}

// parseForwardComment 解析 comment，返回 token 与备注（非本面板规则返回空）。
func parseForwardComment(comment string) (token, remark string) {
	if !strings.HasPrefix(comment, forwardMarkPrefix) {
		return ``, ``
	}
	body := strings.TrimPrefix(comment, forwardMarkPrefix)
	if idx := strings.Index(body, `|`); idx >= 0 {
		return body[:idx], body[idx+1:]
	}
	return body, ``
}
