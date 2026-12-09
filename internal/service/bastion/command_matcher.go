// command_matcher.go 敏感命令匹配引擎。
//
// 会话建立时把启用中的规则一次性编译成 matcher（禁命令表），之后每条
// 提取出的命令行只做内存匹配，不再碰数据库——拦截路径必须足够快，
// 慢一点就会拖住键盘回显。
package bastion

import (
	"regexp"
	"strings"
	"sync"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	cmdrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastioncommand"

	"go.uber.org/zap"
)

// compiledRule 编译后的规则。
type compiledRule struct {
	id   uint
	cmd  string
	re   *regexp.Regexp // 正则规则（子串规则为 nil）
	expr string         // 子串规则原文（正则规则为空）
}

// CommandMatcher 禁用命令匹配器（只读，可被多会话共享）。
type CommandMatcher struct {
	rules []compiledRule
}

// Match 返回命中的规则；未命中返回 nil。
func (m *CommandMatcher) Match(line string) *compiledRule {
	if m == nil || len(m.rules) == 0 {
		return nil
	}
	line = strings.TrimSpace(line)
	if strings.Compare(line, ``) == 0 {
		return nil
	}
	for i := range m.rules {
		r := &m.rules[i]
		if r.re != nil {
			if r.re.MatchString(line) {
				return r
			}
			continue
		}
		if strings.Compare(r.expr, ``) != 0 && strings.Contains(line, r.expr) {
			return r
		}
	}
	return nil
}

// RuleId 命中规则的主键（未命中为 0）。
func (r *compiledRule) RuleId() uint {
	if r == nil {
		return 0
	}
	return r.id
}

// RuleCmd 命中规则原文。
func (r *compiledRule) RuleCmd() string {
	if r == nil {
		return ``
	}
	return r.cmd
}

// emptyMatcher 无规则时的共享实例（不拦截任何命令）。
var emptyMatcher = &CommandMatcher{}

var (
	matcherCache   *CommandMatcher // 最近一次编译结果（规则变更后置空）
	matcherCacheMu sync.RWMutex
)

// loadMatcher 读取并编译启用中的规则；读库失败时降级为空表（不阻断会话）。
func loadMatcher() *CommandMatcher {
	matcherCacheMu.RLock()
	cached := matcherCache
	matcherCacheMu.RUnlock()
	if cached != nil {
		return cached
	}
	rows, err := cmdrepo.New().EnabledRules()
	if err != nil {
		logger.Error(`加载敏感命令规则失败（本次会话不做命令拦截）`, zap.Error(err))
		return emptyMatcher
	}
	m := CompileRules(rows)
	matcherCacheMu.Lock()
	matcherCache = m
	matcherCacheMu.Unlock()
	return m
}

// invalidateMatcher 规则变更后调用，使下一次会话重新编译。
func invalidateMatcher() {
	matcherCacheMu.Lock()
	matcherCache = nil
	matcherCacheMu.Unlock()
}

// CompileRules 把规则行编译成匹配器；正则写错的行跳过并记日志（不阻断会话建立）。
func CompileRules(rows []*bastiondata.CommandRule) *CommandMatcher {
	out := make([]compiledRule, 0, len(rows))
	for _, row := range rows {
		if row == nil || !row.Enable {
			continue
		}
		cmd := strings.TrimSpace(row.Cmd)
		if strings.Compare(cmd, ``) == 0 {
			continue
		}
		item := compiledRule{id: row.Id, cmd: cmd}
		if strings.Compare(row.Match, bastiondata.MatchRegex) == 0 {
			re, err := regexp.Compile(cmd)
			if err != nil {
				logger.Warn(`敏感命令正则无效，已跳过该规则`,
					zap.Uint(`rule_id`, row.Id), zap.String(`pattern`, cmd), zap.Error(err))
				continue
			}
			item.re = re
		} else {
			item.expr = cmd
		}
		out = append(out, item)
	}
	return &CommandMatcher{rules: out}
}
