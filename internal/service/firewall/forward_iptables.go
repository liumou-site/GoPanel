// forward_iptables.go 端口转发 iptables 后端：初始化与规则添加。
package firewall

import (
	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// fwdIptChain nat 表专用链：承载 DNAT / REDIRECT 主规则，
// 由 PREROUTING（外部流量）与 OUTPUT（本机流量）统一跳转，
// 独立成链便于识别、解绑与整体清理。
const fwdIptChain = `GOPANEL_FWD`

type fwdIptables struct {
	runner *Runner
}

func (b *fwdIptables) Kind() Backend { return BackendIptables }

// Present iptables 存在且能读取 nat 表（需 root）。
func (b *fwdIptables) Present() bool {
	if !b.runner.Exists(`iptables`) {
		return false
	}
	_, err := b.runner.Output(`iptables`, `-t`, `nat`, `-S`)
	return err == nil
}

// Ensured 专用链存在且 PREROUTING / OUTPUT 已跳转。
func (b *fwdIptables) Ensured() bool {
	if _, err := b.runner.Output(`iptables`, `-t`, `nat`, `-S`, fwdIptChain); err != nil {
		return false
	}
	return b.hasJump(`PREROUTING`) && b.hasJump(`OUTPUT`)
}

// Ensure 幂等初始化专用链与跳转。
func (b *fwdIptables) Ensure() error {
	_, _ = b.runner.Run(`iptables`, `-t`, `nat`, `-N`, fwdIptChain) // 已存在报错忽略
	if err := b.ensureJump(`PREROUTING`); err != nil {
		return err
	}
	return b.ensureJump(`OUTPUT`)
}

func (b *fwdIptables) hasJump(chain string) bool {
	res, err := b.runner.Run(`iptables`, `-t`, `nat`, `-C`, chain, `-j`, fwdIptChain)
	return err == nil && res.ExitCode == 0
}

func (b *fwdIptables) ensureJump(chain string) error {
	if b.hasJump(chain) {
		return nil
	}
	_, err := b.runner.Output(`iptables`, `-t`, `nat`, `-A`, chain, `-j`, fwdIptChain)
	return err
}

// Add 新增转发：主规则写入专用链；远程转发补 masquerade 与 FORWARD 放行。
func (b *fwdIptables) Add(opt *firewalldata.PortForwardOption, local bool) error {
	comment := forwardComment(opt, local)
	main := b.mainArgs(`-A`, opt, local, comment)
	if _, err := b.runner.Output(`iptables`, main...); err != nil {
		return err
	}
	if local {
		return nil
	}
	if err := b.addMasquerade(opt, comment); err != nil {
		return err
	}
	return b.addForwardAccept(opt)
}

// mainArgs 组装专用链主规则（verb 为 -A / -D）。
func (b *fwdIptables) mainArgs(verb string, opt *firewalldata.PortForwardOption, local bool, comment string) []string {
	args := []string{`-t`, `nat`, verb, fwdIptChain}
	if opt.InIface != `` {
		args = append(args, `-i`, opt.InIface)
	}
	args = append(args, `-p`, opt.Protocol, `--dport`, opt.SrcPort,
		`-m`, `comment`, `--comment`, comment)
	if local {
		return append(args, `-j`, `REDIRECT`, `--to-ports`, opt.DstPort)
	}
	return append(args, `-j`, `DNAT`, `--to-destination`, opt.DstIP+`:`+opt.DstPort)
}

// addMasquerade 远程转发回包源地址伪装。
func (b *fwdIptables) addMasquerade(opt *firewalldata.PortForwardOption, comment string) error {
	args := []string{`-t`, `nat`, `-A`, `POSTROUTING`, `-d`, opt.DstIP, `-p`, opt.Protocol,
		`--dport`, opt.DstPort, `-m`, `comment`, `--comment`, comment, `-j`, `MASQUERADE`}
	_, err := b.runner.Output(`iptables`, args...)
	return err
}

// addForwardAccept FORWARD 链放行去程与回程（已存在则跳过）。
func (b *fwdIptables) addForwardAccept(opt *firewalldata.PortForwardOption) error {
	goRule := []string{`-d`, opt.DstIP, `-p`, opt.Protocol, `--dport`, opt.DstPort, `-j`, `ACCEPT`}
	if err := b.ensureFilter(goRule); err != nil {
		return err
	}
	backRule := []string{`-s`, opt.DstIP, `-p`, opt.Protocol, `--sport`, opt.DstPort, `-j`, `ACCEPT`}
	return b.ensureFilter(backRule)
}

func (b *fwdIptables) ensureFilter(rule []string) error {
	if res, _ := b.runner.Run(`iptables`, append([]string{`-C`, `FORWARD`}, rule...)...); res.ExitCode == 0 {
		return nil
	}
	_, err := b.runner.Output(`iptables`, append([]string{`-A`, `FORWARD`}, rule...)...)
	return err
}

// fwdOptionFromRule 由实体反构入参（删除时重建规则用）。
func fwdOptionFromRule(f *firewalldata.PortForward) *firewalldata.PortForwardOption {
	return &firewalldata.PortForwardOption{
		Protocol: f.Protocol, SrcPort: f.SrcPort, DstIP: f.DstIP,
		DstPort: f.DstPort, InIface: f.InIface, Remark: f.Remark,
	}
}
