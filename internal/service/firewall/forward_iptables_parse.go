// forward_iptables_parse.go 端口转发 iptables 后端：列表解析、删除、持久化。
package firewall

import (
	"errors"
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// List 解析专用链规则（iptables -t nat -S GOPANEL_FWD）。
func (b *fwdIptables) List() ([]*firewalldata.PortForward, error) {
	out, err := b.runner.Output(`iptables`, `-t`, `nat`, `-S`, fwdIptChain)
	if err != nil {
		// 链不存在（未初始化或已被外部清空）视为空列表，不报错；
		// 其余错误（如权限不足）照常上报，让前端看到真实原因。
		if strings.Contains(err.Error(), `No chain/target/match by that name`) {
			return []*firewalldata.PortForward{}, nil
		}
		return nil, err
	}
	list := make([]*firewalldata.PortForward, 0, 8)
	for _, line := range strings.Split(out, "\n") {
		if f := parseFwdIptLine(line); f != nil {
			list = append(list, f)
		}
	}
	return list, nil
}

// parseFwdIptLine 解析单条 -S 规则为转发实体。
func parseFwdIptLine(line string) *firewalldata.PortForward {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, `-A `+fwdIptChain) {
		return nil
	}
	f := &firewalldata.PortForward{
		Backend: string(BackendIptables), Raw: line, Status: firewalldata.ForwardActive,
		Protocol: fieldAfter(line, `-p`), SrcPort: fieldAfter(line, `--dport`),
		InIface: fieldAfter(line, `-i`),
	}
	if c := segmentBetween(line, `--comment `, ` -j `); c != `` {
		// iptables -S 对含空格/特殊字符的 comment 会加双引号包裹，先去掉
		_, f.Remark = parseForwardComment(strings.Trim(strings.TrimSpace(c), `"`))
	}
	switch {
	case strings.Contains(line, `-j DNAT --to-destination `):
		target := strings.TrimSpace(segmentAfter(line, `-j DNAT --to-destination `))
		f.DstIP, f.DstPort = splitHostPort(target)
		f.Local = false
	case strings.Contains(line, `-j REDIRECT --to-ports `):
		f.DstPort = strings.TrimSpace(segmentAfter(line, `-j REDIRECT --to-ports `))
		f.DstIP = `127.0.0.1`
		f.Local = true
	default:
		return nil
	}
	f.ID = fmt.Sprintf(`iptables|%s|%s|%s|%s`, f.Protocol, f.SrcPort, f.DstIP, f.DstPort)
	return f
}

// Remove 删除主规则及远程转发的配套规则。
func (b *fwdIptables) Remove(f *firewalldata.PortForward) error {
	opt := fwdOptionFromRule(f)
	comment := forwardComment(opt, f.Local)
	main := b.mainArgs(`-D`, opt, f.Local, comment)
	if res, err := b.runner.Run(`iptables`, main...); err != nil || res.ExitCode != 0 {
		b.removeMainByRaw(f) // 结构化失败时按原始文本兜底
	}
	if !f.Local {
		b.removeCompanion(f, comment)
	}
	return nil
}

// removeMainByRaw 直接用 -S 原文转 -D（兜底，备注含空格时可能失败）。
func (b *fwdIptables) removeMainByRaw(f *firewalldata.PortForward) {
	if f.Raw == `` || !strings.HasPrefix(f.Raw, `-A `) {
		return
	}
	_, _ = b.runner.Run(`sh`, `-c`, `iptables -t nat `+strings.Replace(f.Raw, `-A`, `-D`, 1))
}

// removeCompanion 删除 POSTROUTING masquerade 与 FORWARD 放行规则（缺失忽略）。
func (b *fwdIptables) removeCompanion(f *firewalldata.PortForward, comment string) {
	masq := []string{`-t`, `nat`, `-D`, `POSTROUTING`, `-d`, f.DstIP, `-p`, f.Protocol,
		`--dport`, f.DstPort, `-m`, `comment`, `--comment`, comment, `-j`, `MASQUERADE`}
	if res, _ := b.runner.Run(`iptables`, masq...); res.ExitCode != 0 {
		_, _ = b.runner.Run(`iptables`, masq[:8]...) // 兜底：不带 comment（前缀不足以定位，仅尝试）
	}
	_, _ = b.runner.Run(`iptables`, `-D`, `FORWARD`, `-d`, f.DstIP, `-p`, f.Protocol, `--dport`, f.DstPort, `-j`, `ACCEPT`)
	_, _ = b.runner.Run(`iptables`, `-D`, `FORWARD`, `-s`, f.DstIP, `-p`, f.Protocol, `--sport`, f.DstPort, `-j`, `ACCEPT`)
}

// Persist 持久化 nat/filter 规则（重启不丢失）。
func (b *fwdIptables) Persist() error {
	for _, c := range [][]string{{`netfilter-persistent`, `save`}, {`service`, `iptables`, `save`}} {
		if res, err := b.runner.Run(c[0], c[1:]...); err == nil && res.ExitCode == 0 {
			return nil
		}
	}
	const saveFallback = `mkdir -p /etc/iptables && iptables-save > /etc/iptables/rules.v4`
	if res, err := b.runner.Run(`sh`, `-c`, saveFallback); err == nil && res.ExitCode == 0 {
		return nil
	}
	return errors.New(`未找到可用的 iptables 持久化工具（iptables-persistent / iptables-services）`)
}

// fieldAfter 取 flag 后第一个字段。
func fieldAfter(line, flag string) string {
	idx := strings.Index(line, flag+` `)
	if idx < 0 {
		return ``
	}
	return strings.Fields(line[idx+len(flag)+1:])[0]
}

// segmentBetween 取 start 与 end 之间的文本（用于含空格的 comment）。
func segmentBetween(line, start, end string) string {
	i := strings.Index(line, start)
	if i < 0 {
		return ``
	}
	rest := line[i+len(start):]
	if j := strings.Index(rest, end); j >= 0 {
		return rest[:j]
	}
	return rest
}

// segmentAfter 取 marker 之后的全部文本。
func segmentAfter(line, marker string) string {
	i := strings.Index(line, marker)
	if i < 0 {
		return ``
	}
	return line[i+len(marker):]
}

// splitHostPort 拆分 host:port（IPv4）。
func splitHostPort(target string) (host, port string) {
	if idx := strings.LastIndex(target, `:`); idx >= 0 {
		return target[:idx], target[idx+1:]
	}
	return target, ``
}
