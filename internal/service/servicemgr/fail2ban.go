// fail2ban.go Fail2ban 封禁概览（fail2ban-client 文本输出解析）。
//
// fail2ban-client 无 JSON 输出，状态信息为固定布局的缩进文本：
//
//	fail2ban-client status           → Jail list:	sshd, nginx-badbot
//	fail2ban-client status <jail>    → Currently banned / Total banned / Banned IP list
//
// 解析按「字段名: 值」逐行提取，字段缺失视为 0 / 空（版本间布局有差异）。
package servicemgr

import (
	"fmt"
	"sort"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// Fail2banOverview 查询全部 jail 的封禁概览（fail2ban 未安装时返回 ErrNotFound）。
func (s *Service) Fail2banOverview() (*servicemgrdata.Fail2banOverview, error) {
	entry := findEntry(`fail2ban`)
	if entry == nil {
		return nil, fmt.Errorf("%w: Fail2ban 不在管理清单内", ErrNotFound)
	}
	bin := s.binPath(entry.Binaries)
	if strings.Compare(bin, "") == 0 {
		return nil, fmt.Errorf("%w: Fail2ban 未安装", ErrNotFound)
	}
	out, err := s.run(bin, "status")
	if err != nil {
		return nil, gcsexec.ErrorWithOutput(
			fmt.Errorf("读取 Fail2ban 状态失败（服务未运行或权限不足）: %w", err), out)
	}
	names := parseJailList(out)
	if len(names) == 0 {
		return &servicemgrdata.Fail2banOverview{Jails: []servicemgrdata.Fail2banJail{}}, nil
	}
	jails := make([]servicemgrdata.Fail2banJail, 0, len(names))
	for _, name := range names {
		jail := s.fail2banJail(bin, name)
		jails = append(jails, jail)
	}
	sort.Slice(jails, func(i, j int) bool { return jails[i].Name < jails[j].Name })
	return &servicemgrdata.Fail2banOverview{
		TotalBanned: totalBannedOf(jails),
		Jails:       jails,
	}, nil
}

// fail2banJail 查询单个 jail 的封禁详情（读取失败时返回零值条目不阻断整体）。
func (s *Service) fail2banJail(bin, name string) servicemgrdata.Fail2banJail {
	jail := servicemgrdata.Fail2banJail{
		Name:      name,
		BannedIPs: []string{},
	}
	out, err := s.run(bin, "status", name)
	if err != nil {
		return jail
	}
	jail.CurrentlyBanned = statusFieldInt(out, "Currently banned")
	jail.TotalBanned = statusFieldInt(out, "Total banned")
	if ips := statusFieldValue(out, "Banned IP list"); strings.Compare(ips, "") != 0 {
		jail.BannedIPs = strings.FieldsFunc(ips, func(r rune) bool { return r == ' ' || r == '\t' })
	}
	if files := statusFieldValue(out, "File list"); strings.Compare(files, "") != 0 {
		jail.FileList = strings.FieldsFunc(files, func(r rune) bool { return r == ' ' || r == '\t' })
	}
	return jail
}

// parseJailList 从 `fail2ban-client status` 输出提取 jail 名清单
func parseJailList(out string) []string {
	value := statusFieldValue(out, "Jail list")
	if strings.Compare(value, "") == 0 {
		return nil
	}
	names := []string{}
	for _, name := range strings.Split(value, ",") {
		if name = strings.TrimSpace(name); strings.Compare(name, "") != 0 {
			names = append(names, name)
		}
	}
	return names
}

// statusFieldValue 提取状态文本中指定字段的值（匹配行内首个冒号后的内容）
func statusFieldValue(out, field string) string {
	for _, line := range strings.Split(out, "\n") {
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		if strings.Contains(line[:idx], field) {
			return strings.TrimSpace(line[idx+1:])
		}
	}
	return ""
}

// statusFieldInt 提取整数字段（缺失或非数字返回 0）
func statusFieldInt(out, field string) int {
	value := statusFieldValue(out, field)
	n := 0
	for _, r := range value {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// totalBannedOf 汇总各 jail 当前封禁总数
func totalBannedOf(jails []servicemgrdata.Fail2banJail) int {
	total := 0
	for _, jail := range jails {
		total += jail.CurrentlyBanned
	}
	return total
}
