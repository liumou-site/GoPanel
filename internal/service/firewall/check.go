// check.go 规则体检：规则指纹与归一化（各判定共用的基础）。
//
// 体检是只读的：不修改任何规则，只回答「现在这套规则里有没有坑」。
// 本文件只放「怎么算同一条规则」的归一化逻辑，具体判定分散在：
//   - check_detect.go     重复 / 宽放行 / 影子规则
//   - check_configured.go 已配置未生效（看生效状态，不看规则文本）
//   - check_match.go      匹配范围的包含判定（影子规则用）
//   - check_report.go     结论的可读描述与排序
//   - check_suite.go      体检编排（查什么、按什么顺序、如何汇总）
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// ruleFingerprint 规则指纹：把「同样的规则」归一化到同一个字符串。
//
// 备份规则（BackupPolicy）等字段不参与比较，因为它们不影响匹配结果。
func ruleFingerprint(r *firewalldata.Rule) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(r.Direction)),
		strings.ToLower(strings.TrimSpace(r.Action)),
		strings.ToLower(normalizeProtocol(r.Protocol)),
		normalizePort(r.Port),
		strings.TrimSpace(r.Source),
		strings.TrimSpace(r.Dest),
	}, `|`)
}

// normalizeProtocol 归一化协议：空与 any 等价（表示全部协议）。
func normalizeProtocol(proto string) string {
	proto = strings.ToLower(strings.TrimSpace(proto))
	if strings.EqualFold(proto, `any`) {
		return ``
	}
	return proto
}

// normalizePort 归一化端口：去掉空白，其它原样（80 与 80-80 视为不同，避免误报）。
func normalizePort(port string) string {
	return strings.Join(strings.Fields(port), ``)
}

// matchKey 规则的匹配条件（不含动作），用于判断谁覆盖谁。
type matchKey struct {
	Direction string // 方向
	Protocol  string // 协议（空=全部）
	Port      string // 端口（空=全部）
	Source    string // 来源（空=全部）
	Dest      string // 目标（空=全部）
}

// matchKeyOf 提取匹配条件。
//
// 来源与目标可能同时出现（AND 关系），此处保留原值，
// 由 covers 按 CIDR 包含关系逐项判定。
func matchKeyOf(r *firewalldata.Rule) matchKey {
	return matchKey{
		Direction: strings.ToLower(strings.TrimSpace(r.Direction)),
		Protocol:  normalizeProtocol(r.Protocol),
		Port:      normalizePort(r.Port),
		Source:    strings.TrimSpace(r.Source),
		Dest:      strings.TrimSpace(r.Dest),
	}
}

// covers 判断 a 的匹配范围是否完全包含 b（a 在前时 b 永不生效）。
func covers(a, b matchKey) bool {
	if strings.Compare(a.Direction, b.Direction) != 0 {
		return false
	}
	if !coversValue(a.Protocol, b.Protocol) || !coversPort(a.Port, b.Port) {
		return false
	}
	return coversAddress(a.Source, b.Source) && coversAddress(a.Dest, b.Dest)
}

// coversValue 集合型条件（协议）的包含判断：空表示全部，空覆盖一切。
func coversValue(a, b string) bool {
	return strings.Compare(a, ``) == 0 || strings.EqualFold(a, b)
}

// coversPort 端口的包含判断：空表示全部端口，相等或数值范围包含才算覆盖。
func coversPort(a, b string) bool {
	if strings.Compare(a, ``) == 0 {
		return true
	}
	if strings.Compare(a, b) == 0 {
		return true
	}
	aStart, aEnd, aok := portRange(a)
	bStart, bEnd, bok := portRange(b)
	if !aok || !bok {
		return false
	}
	return aStart <= bStart && aEnd >= bEnd
}

// portRange 解析端口或端口范围，返回闭区间。
func portRange(port string) (int, int, bool) {
	parts := strings.SplitN(port, `-`, 2)
	if len(parts) == 0 {
		return 0, 0, false
	}
	start, ok := parsePort(parts[0])
	if !ok {
		return 0, 0, false
	}
	if len(parts) == 1 {
		return start, start, true
	}
	end, ok := parsePort(parts[1])
	if !ok || end < start {
		return 0, 0, false
	}
	return start, end, true
}

// CheckRules 对规则列表做体检。
//
// Docker 自动配置的规则先剔除再体检：它们是 Docker 自己维护的（随容器增删），
// 判成「宽放行 / 重复」只会干扰用户处理自己真正该改的规则；剔除条数回给前端说明。
func (s *FirewallService) CheckRules(backend string, req *RuleQuery) (*firewalldata.RuleCheckResult, error) {
	rules, err := s.ListRules(backend, req)
	if err != nil {
		return nil, err
	}
	kept, skipped := excludeDockerRules(rules)
	result := CheckRules(kept)
	result.SkippedDocker = skipped
	return result, nil
}
