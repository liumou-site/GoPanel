// forward_nft_parse.go 端口转发 nftables 后端：列表解析、删除、持久化。
package firewall

import (
	"errors"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// List 以带句柄文本解析 prerouting 链规则（output/postrouting 为配套，不重复列）。
func (b *fwdNftables) List() ([]*firewalldata.PortForward, error) {
	out, err := b.runner.Output(`nft`, `-a`, `list`, `table`, fwdNftFamily, fwdNftTable)
	if err != nil {
		// 表不存在（未初始化或已被外部清空）视为空列表，不报错；
		// 其余错误（如权限不足）照常上报。
		if strings.Contains(err.Error(), `No such file or directory`) {
			return []*firewalldata.PortForward{}, nil
		}
		return nil, err
	}
	list := make([]*firewalldata.PortForward, 0, 8)
	currentChain := ``
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, `chain `) && strings.HasSuffix(line, `{`) {
			currentChain = strings.Fields(line)[1]
			continue
		}
		if currentChain == fwdNftPre && strings.Contains(line, `# handle `) {
			if f := parseFwdNftLine(line); f != nil {
				list = append(list, f)
			}
		}
	}
	return list, nil
}

// parseFwdNftLine 解析 prerouting 单条规则文本。
func parseFwdNftLine(line string) *firewalldata.PortForward {
	handle := strings.TrimSpace(segmentAfter(line, `# handle `))
	if handle == `` {
		return nil
	}
	f := &firewalldata.PortForward{
		Backend: string(BackendNftables), ID: `nftables|` + handle,
		Raw: line, Status: firewalldata.ForwardActive, InIface: quotedAfter(line, `iifname`),
	}
	_, f.Remark = parseForwardComment(nftCommentText(line))
	// comment 之前的头部不含空格干扰，用于解析协议/端口/目标
	head := line
	if idx := strings.Index(line, ` comment "`); idx >= 0 {
		head = line[:idx]
	}
	fields := strings.Fields(head)
	for i, t := range fields {
		if t == `dport` && i >= 1 && i+1 < len(fields) {
			f.Protocol, f.SrcPort = fields[i-1], fields[i+1]
		}
	}
	switch {
	case strings.Contains(head, ` dnat to `):
		f.DstIP, f.DstPort = splitHostPort(strings.TrimSpace(segmentAfter(head, ` dnat to `)))
		f.Local = false
	case strings.Contains(head, ` redirect to `):
		f.DstPort = strings.TrimSpace(segmentAfter(head, ` redirect to `))
		f.DstIP, f.Local = `127.0.0.1`, true
	default:
		return nil
	}
	return f
}

// Remove 按 comment 匹配所有链中的配套规则，逐句柄删除。
func (b *fwdNftables) Remove(f *firewalldata.PortForward) error {
	comment := forwardComment(fwdOptionFromRule(f), f.Local)
	out, err := b.runner.Output(`nft`, `-a`, `list`, `table`, fwdNftFamily, fwdNftTable)
	if err != nil {
		return err
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.Contains(line, `# handle `) || nftCommentText(line) != comment {
			continue
		}
		handle := strings.TrimSpace(segmentAfter(line, `# handle `))
		_, _ = b.runner.Run(`nft`, `delete`, `rule`, fwdNftFamily, fwdNftTable, `handle`, handle)
	}
	return nil
}

// Persist 导出专用表到独立文件，并确保 nftables.conf include 之。
func (b *fwdNftables) Persist() error {
	const script = `nft list table ip gopanel_fwd > /etc/nftables_gopanel_forward.nft && ` +
		`(grep -q 'nftables_gopanel_forward.nft' /etc/nftables.conf 2>/dev/null || ` +
		`echo 'include "/etc/nftables_gopanel_forward.nft"' >> /etc/nftables.conf)`
	res, err := b.runner.Run(`sh`, `-c`, script)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return errors.New(`nftables 规则持久化失败，请检查 /etc/nftables.conf`)
	}
	return nil
}

// nftCommentText 取规则行中 comment "..." 的内容。
func nftCommentText(line string) string {
	return quotedAfter(line, `comment`)
}

// quotedAfter 取 keyword 之后第一对双引号内的文本。
func quotedAfter(line, keyword string) string {
	i := strings.Index(line, keyword)
	if i < 0 {
		return ``
	}
	seg := line[i+len(keyword):]
	q1 := strings.Index(seg, `"`)
	if q1 < 0 {
		return ``
	}
	q2 := strings.Index(seg[q1+1:], `"`)
	if q2 < 0 {
		return ``
	}
	return seg[q1+1 : q1+1+q2]
}
