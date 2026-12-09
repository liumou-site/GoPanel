package firewall

import (
	"encoding/json"
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// nftablesBackend nftables 实现
//
// 使用 `nft -j list ruleset`（JSON 输出）解析规则，避免解析人类可读文本；
// 新增/删除规则时通过带句柄（handle）的原生命令下发，句柄可精确定位规则。
type nftablesBackend struct {
	runner *Runner // 命令执行器
}

func newNftables(runner *Runner) *nftablesBackend {
	return &nftablesBackend{runner: runner}
}

// Kind 实现类型
func (b *nftablesBackend) Kind() Backend { return BackendNftables }

// probe 探测 nftables 状态
func (b *nftablesBackend) probe() *firewalldata.Status {
	if !b.runner.Exists(`nft`) {
		return nil
	}
	status := &firewalldata.Status{Supported: true}
	if out, err := b.runner.Output(`nft`, `--version`); err == nil {
		status.Version = out
	}
	if _, err := b.runner.Output(`nft`, `list`, `ruleset`); err != nil {
		status.Message = `nftables 无法读取规则集，请确认以 root 运行`
		return status
	}
	// nftables 无独立服务进程，规则集可读即视为启用（由 systemd nftables.service 持久化）
	status.Enabled = b.serviceActive()
	status.Running = status.Enabled
	if !status.Enabled {
		status.Message = `nftables 已就绪但未启用（nftables.service 未运行）`
	}
	return status
}

// serviceActive 判断 nftables.service 是否处于 active
func (b *nftablesBackend) serviceActive() bool {
	out, err := b.runner.Output(`systemctl`, `is-active`, `nftables`)
	return err == nil && strings.Compare(strings.TrimSpace(out), `active`) == 0
}

// nftRuleSet nft -j list ruleset 的 JSON 结构（仅保留所需字段）
type nftRuleSet struct {
	Nftables []nftItem `json:"nftables"` // nft JSON 记录列表
}

// nftItem 单条 nft JSON 记录，按可能出现的键取值
type nftItem struct {
	Rule *nftRule `json:"rule"`      // 规则记录（无规则时为 nil）
	Meta *nftMeta `json:"metatable"` // 表元数据
}

// nftMeta 元数据（表名等）
type nftMeta struct {
	Table string `json:"table"` // 表名
}

// nftRule nft 规则（含表达式、句柄与归属表/链）
type nftRule struct {
	Family  string        `json:"family"`  // 协议族（ip/ip6/inet）
	Table   string        `json:"table"`   // 所属表
	Chain   string        `json:"chain"`   // 所属链
	Handle  int           `json:"handle"`  // 规则句柄（精确定位与删除用）
	Comment string        `json:"comment"` // 规则备注
	Expr    []interface{} `json:"expr"`    // 表达式列表（匹配与动作）
}

// List 查询规则列表（解析 nft JSON 输出）
func (b *nftablesBackend) List(q *RuleQuery) ([]*firewalldata.Rule, error) {
	out, err := b.runner.Output(`nft`, `-j`, `list`, `ruleset`)
	if err != nil {
		return nil, err
	}
	rules := parseNftRules(out)
	return filterRules(rules, q), nil
}

// parseNftRules 解析 nft JSON 规则集为统一规则模型
func parseNftRules(out string) []*firewalldata.Rule {
	var set nftRuleSet
	if err := json.Unmarshal([]byte(out), &set); err != nil {
		return nil
	}
	rules := make([]*firewalldata.Rule, 0, 16)
	for _, item := range set.Nftables {
		if item.Rule == nil {
			continue
		}
		r := item.Rule
		// 仅关注 filter 表中的规则（nat/mangle 不属于常规访问控制）
		zone := r.Table + `/` + r.Chain
		if strings.Compare(r.Family, ``) != 0 {
			zone = r.Family + `/` + zone
		}
		rule := &firewalldata.Rule{
			ID:        fmt.Sprintf(`%s|%s|%d`, r.Table, r.Chain, r.Handle),
			Backend:   string(BackendNftables),
			Zone:      zone,
			Remark:    r.Comment,
			Direction: string(DirectionIn),
			Raw:       nftRuleText(r),
		}
		applyNftExpr(rule, r.Expr)
		if strings.Compare(rule.Action, ``) == 0 {
			// 无终结动作的规则（如仅计数）不作为访问控制规则展示
			continue
		}
		rules = append(rules, rule)
	}
	return rules
}

// Add 新增规则：向指定表/链插入带句柄的规则
