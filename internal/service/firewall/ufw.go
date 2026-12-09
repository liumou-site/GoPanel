package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// ufwBackend ufw 实现（Ubuntu / Debian）
//
// 规则以 `ufw status numbered` 的编号为 ID，删除时使用 `ufw --force delete <n>`。
// ufw 的规则顺序会影响匹配结果，因此统一使用编号删除而非按内容删除。
type ufwBackend struct {
	runner *Runner // 命令执行器
}

func newUfw(runner *Runner) *ufwBackend {
	return &ufwBackend{runner: runner}
}

// Kind 实现类型
func (b *ufwBackend) Kind() Backend { return BackendUfw }

// probe 探测 ufw 状态
func (b *ufwBackend) probe() *firewalldata.Status {
	if !b.runner.Exists(`ufw`) {
		return nil
	}
	status := &firewalldata.Status{Supported: true}
	if out, err := b.runner.Output(`ufw`, `version`); err == nil {
		status.Version = parseUfwVersion(out)
	}
	out, err := b.runner.Output(`ufw`, `status`)
	if err != nil {
		status.Message = `ufw 已安装但无法读取状态，请确认以 root 运行`
		return status
	}
	status.Enabled = strings.Contains(out, `Status: active`)
	status.Running = status.Enabled
	if !status.Enabled {
		status.Message = `ufw 已安装但未启用`
	}
	return status
}

// parseUfwVersion 从 `ufw version` 输出中提取版本号行
func parseUfwVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, `ufw `) {
			return line
		}
	}
	return strings.TrimSpace(out)
}

// List 查询规则：解析 `ufw status numbered` 输出
func (b *ufwBackend) List(q *RuleQuery) ([]*firewalldata.Rule, error) {
	out, err := b.runner.Output(`ufw`, `status`, `numbered`)
	if err != nil {
		return nil, err
	}
	return filterRules(parseUfwRules(out), q), nil
}

// parseUfwRule 解析单行 ufw 规则：
//
//	[ 1] 22/tcp                     ALLOW IN    Anywhere
//	[ 2] 80/tcp                     DENY IN     10.0.0.0/8
//	[ 3] Anywhere                   ALLOW OUT   Anywhere on eth0
func parseUfwRule(line string) *firewalldata.Rule {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, `[`) {
		return nil
	}
	end := strings.Index(line, `]`)
	if end < 0 {
		return nil
	}
	id := strings.TrimSpace(line[1:end])
	body := strings.TrimSpace(line[end+1:])
	body = strings.Join(strings.Fields(body), ` `)
	if strings.Compare(body, ``) == 0 || strings.HasPrefix(body, `To`) {
		return nil
	}

	fields := strings.Fields(body)
	action := ``
	dir := DirectionIn
	actionIdx := -1
	for i, f := range fields {
		upper := strings.ToUpper(f)
		if !strings.EqualFold(upper, `ALLOW`) && !strings.EqualFold(upper, `DENY`) && !strings.EqualFold(upper, `REJECT`) && !strings.EqualFold(upper, `LIMIT`) {
			continue
		}
		action = strings.ToLower(upper)
		actionIdx = i
		// 动作后紧跟的方向字段
		if i+1 < len(fields) {
			switch strings.ToUpper(fields[i+1]) {
			case `IN`:
				dir = DirectionIn
			case `OUT`:
				dir = DirectionOut
			}
		}
		break
	}
	if actionIdx < 0 {
		return nil
	}
	if strings.EqualFold(action, `limit`) {
		action = string(ActionAllow)
	}
	rule := &firewalldata.Rule{
		ID:        id,
		Backend:   string(BackendUfw),
		Action:    action,
		Direction: string(dir),
		Raw:       body,
	}
	// 动作前的字段为「目标」（端口/协议或 Address）
	rule.Port, rule.Protocol, rule.Dest = parseUfwTarget(strings.Join(fields[:actionIdx], ` `))
	// 动作后的字段为「来源」
	srcStart := actionIdx + 1
	if srcStart < len(fields) {
		if strings.EqualFold(fields[srcStart], `IN`) || strings.EqualFold(fields[srcStart], `OUT`) {
			srcStart++
		}
	}
	if srcStart < len(fields) {
		rule.Source = strings.Join(fields[srcStart:], ` `)
	}
	if strings.Compare(rule.Source, `Anywhere`) == 0 || strings.Compare(rule.Source, `Anywhere (v6)`) == 0 {
		rule.Source = ``
	}
	return rule
}

// parseUfwTarget 解析 ufw 规则目标：22/tcp、80、Anywhere 等
func parseUfwTarget(target string) (port, protocol, dest string) {
	target = strings.TrimSpace(target)
	if strings.Compare(target, ``) == 0 || strings.HasPrefix(target, `Anywhere`) {
		return ``, ``, ``
	}
	if idx := strings.Index(target, ` `); idx > 0 {
		// 形如 "80/tcp on eth0"
		target = target[:idx]
	}
	if portPart, protoPart, ok := strings.Cut(target, `/`); ok {
		port, protocol = portPart, protoPart
	} else {
		port = target
		protocol = `any`
	}
	if !isNumericPort(port) {
		// 非端口则是地址（如 10.0.0.0/8 或 192.168.1.5）
		return ``, ``, target
	}
	return port, protocol, ``
}

// isNumericPort 判断是否为纯数字或端口范围
func isNumericPort(s string) bool {
	s = strings.TrimSpace(s)
	if strings.Compare(s, ``) == 0 {
		return false
	}
	for _, part := range strings.SplitN(s, `-`, 2) {
		if !isDigits(part) {
			return false
		}
	}
	return true
}

// isDigits 判断字符串是否为纯数字
func isDigits(s string) bool {
	if strings.Compare(s, ``) == 0 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// parseUfwRules 解析 `ufw status numbered` 的全部规则行。
func parseUfwRules(out string) []*firewalldata.Rule {
	rules := make([]*firewalldata.Rule, 0, 16)
	for _, line := range strings.Split(out, "\n") {
		if rule := parseUfwRule(line); rule != nil {
			rules = append(rules, rule)
		}
	}
	return rules
}
