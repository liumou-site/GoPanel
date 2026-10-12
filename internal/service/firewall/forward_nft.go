// forward_nft.go 端口转发 nftables 后端：初始化与规则添加。
package firewall

import (
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// 端口转发使用独立的 nft 表（ip = IPv4），与系统防火墙、Docker 的表隔离，
// 表内三条基础链分别挂在 prerouting / output / postrouting，
// 独立成表便于识别、解绑与整体清理。
const (
	fwdNftTable  = `gopanel_fwd`
	fwdNftFamily = `ip`
	fwdNftPre    = `prerouting`
	fwdNftOut    = `output`
	fwdNftPost   = `postrouting`
)

type fwdNftables struct {
	runner *Runner
}

func (b *fwdNftables) Kind() Backend { return BackendNftables }

// Present nft 存在且能读取规则集（需 root）。
func (b *fwdNftables) Present() bool {
	if !b.runner.Exists(`nft`) {
		return false
	}
	_, err := b.runner.Output(`nft`, `list`, `ruleset`)
	return err == nil
}

// Ensured 表与三条基础链均已存在。
func (b *fwdNftables) Ensured() bool {
	out, err := b.runner.Output(`nft`, `-j`, `list`, `table`, fwdNftFamily, fwdNftTable)
	if err != nil {
		return false
	}
	chains := map[string]bool{}
	for _, name := range []string{fwdNftPre, fwdNftOut, fwdNftPost} {
		chains[name] = strings.Contains(out, `"name":"`+name+`"`)
	}
	return chains[fwdNftPre] && chains[fwdNftOut] && chains[fwdNftPost]
}

// Ensure 幂等创建表与缺失的基础链。
func (b *fwdNftables) Ensure() error {
	_, _ = b.runner.Run(`nft`, `create`, `table`, fwdNftFamily, fwdNftTable) // 已存在忽略
	decls := map[string]string{
		fwdNftPre:  `{ type nat hook prerouting priority -100 ; }`,
		fwdNftOut:  `{ type nat hook output priority -100 ; }`,
		fwdNftPost: `{ type nat hook postrouting priority 100 ; }`,
	}
	for name, decl := range decls {
		if b.chainExists(name) {
			continue
		}
		if _, err := b.runner.Output(`nft`, `add`, `chain`, fwdNftFamily, fwdNftTable, name, decl); err != nil {
			return err
		}
	}
	return nil
}

// chainExists 表中是否已存在指定链。
func (b *fwdNftables) chainExists(name string) bool {
	out, err := b.runner.Output(`nft`, `-j`, `list`, `table`, fwdNftFamily, fwdNftTable)
	return err == nil && strings.Contains(out, `"name":"`+name+`"`)
}

// Add 新增转发：prerouting（外部）与 output（本机）各一条；远程补 postrouting masquerade。
func (b *fwdNftables) Add(opt *firewalldata.PortForwardOption, local bool) error {
	comment := forwardComment(opt, local)
	if err := b.addRule(fwdNftPre, b.ruleExpr(opt, local, true), comment); err != nil {
		return err
	}
	if err := b.addRule(fwdNftOut, b.ruleExpr(opt, local, false), comment); err != nil {
		return err
	}
	if local {
		return nil
	}
	post := fmt.Sprintf(`ip daddr %s %s dport %s masquerade`, opt.DstIP, opt.Protocol, opt.DstPort)
	return b.addRule(fwdNftPost, post, comment)
}

// ruleExpr 组装规则表达式（isPre 区分 prerouting / output，仅 prerouting 支持入口网卡）。
func (b *fwdNftables) ruleExpr(opt *firewalldata.PortForwardOption, local, isPre bool) string {
	parts := make([]string, 0, 3)
	if isPre && opt.InIface != `` {
		parts = append(parts, `iifname `+fmt.Sprintf("%q", opt.InIface))
	}
	parts = append(parts, fmt.Sprintf(`%s dport %s`, opt.Protocol, opt.SrcPort))
	if local {
		parts = append(parts, `redirect to `+opt.DstPort)
	} else {
		parts = append(parts, fmt.Sprintf(`dnat to %s:%s`, opt.DstIP, opt.DstPort))
	}
	return strings.Join(parts, ` `)
}

// addRule 向指定链追加带 comment 的规则。
func (b *fwdNftables) addRule(chain, expr, comment string) error {
	_, err := b.runner.Output(`nft`, `add`, `rule`, fwdNftFamily, fwdNftTable,
		chain, expr, `comment`, fmt.Sprintf("%q", comment))
	return err
}
