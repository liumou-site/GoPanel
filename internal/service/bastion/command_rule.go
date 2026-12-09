// command_rule.go 敏感命令规则管理（增删改查 + 预置播种 + 审计查询）。
//
// 规则变更后清空编译缓存，使**下一次**建立会话即生效；
// 已在进行的会话沿用旧禁命令表（不做中途热更新，避免同一会话口径漂移）。
package bastion

import (
	"errors"
	"regexp"
	"strings"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	cmdrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastioncommand"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 规则管理错误哨兵
var (
	// ErrRuleNotFound 规则不存在
	ErrRuleNotFound = errors.New(`命令规则不存在`)
	// ErrBuiltinRuleReadonly 预置规则不可删除（可禁用）
	ErrBuiltinRuleReadonly = errors.New(`系统预置规则不可删除，可将其禁用`)
)

// defaultCommandRules 预置规则（首次启动播种：**默认全部禁用**）。
//
// 默认禁用是刻意的：拦命令会影响现有用户的习惯，开关权交给人。
// 想让「删库跑路」立刻受控，去「敏感命令」页把对应规则的开关打开即可。
func defaultCommandRules() []*bastiondata.CommandRule {
	return []*bastiondata.CommandRule{
		{Cmd: `rm -rf /`, Match: bastiondata.MatchContains, Remark: `禁止直接删除根目录`},
		{Cmd: `mkfs`, Match: bastiondata.MatchContains, Remark: `禁止格式化文件系统`},
		{Cmd: `dd if=`, Match: bastiondata.MatchContains, Remark: `禁止裸写块设备`},
		{Cmd: `shutdown`, Match: bastiondata.MatchContains, Remark: `禁止关机`},
		{Cmd: `reboot`, Match: bastiondata.MatchContains, Remark: `禁止重启`},
		{Cmd: `poweroff`, Match: bastiondata.MatchContains, Remark: `禁止断电`},
		{Cmd: `init 0`, Match: bastiondata.MatchContains, Remark: `禁止切到关机运行级`},
		{Cmd: `:(){`, Match: bastiondata.MatchContains, Remark: `禁止 fork 炸弹`},
		{Cmd: `chmod 777 /`, Match: bastiondata.MatchContains, Remark: `禁止对根目录放开全部权限`},
		{Cmd: `> /dev/sda`, Match: bastiondata.MatchContains, Remark: `禁止覆写磁盘设备`},
		{Cmd: `userdel -r`, Match: bastiondata.MatchContains, Remark: `禁止连带删除用户家目录`},
		{Cmd: `passwd root`, Match: bastiondata.MatchContains, Remark: `禁止在会话内改 root 密码`},
		{Cmd: `iptables -F`, Match: bastiondata.MatchContains, Remark: `禁止清空防火墙规则（可能失联）`},
	}
}

// CommandRuleList 返回全部规则（预置项在前）。
func CommandRuleList() ([]*bastiondata.CommandRule, error) {
	return cmdrepo.New().ListRules()
}

// CommandRuleSave 新增或修改规则（Id 为 0 时新增）。
func CommandRuleSave(in *bastiondata.CommandRule) (*bastiondata.CommandRule, error) {
	if in == nil {
		return nil, berrors.ErrInvalidInput
	}
	in.Normalize()
	if strings.Compare(in.Cmd, ``) == 0 {
		return nil, berrors.ErrInvalidInput
	}
	if !bastiondata.ValidMatch(in.Match) {
		return nil, berrors.ErrInvalidInput
	}
	if strings.Compare(in.Match, bastiondata.MatchRegex) == 0 {
		if _, err := regexp.Compile(in.Cmd); err != nil {
			return nil, errors.New(`正则表达式无效：` + err.Error())
		}
	}
	repo := cmdrepo.New()
	if in.Id == 0 {
		in.Enable = true
		in.Builtin = false
		if err := repo.CreateRule(in); err != nil {
			return nil, err
		}
	} else {
		old, err := repo.GetRule(in.Id)
		if err != nil {
			return nil, ErrRuleNotFound
		}
		old.Cmd, old.Match, old.Remark, old.Enable = in.Cmd, in.Match, in.Remark, in.Enable
		old.Action = `block`
		if err := repo.UpdateRule(old); err != nil {
			return nil, err
		}
		in = old
	}
	invalidateMatcher()
	logger.Info(`敏感命令规则已保存`, zap.Uint(`rule_id`, in.Id), zap.String(`cmd`, in.Cmd))
	return in, nil
}

// CommandRuleDelete 删除规则（预置规则拒绝）。
func CommandRuleDelete(id uint) error {
	repo := cmdrepo.New()
	old, err := repo.GetRule(id)
	if err != nil {
		return ErrRuleNotFound
	}
	if old.Builtin {
		return ErrBuiltinRuleReadonly
	}
	if err := repo.DeleteRule(id); err != nil {
		return err
	}
	invalidateMatcher()
	logger.Info(`敏感命令规则已删除`, zap.Uint(`rule_id`, id), zap.String(`cmd`, old.Cmd))
	return nil
}

// CommandRuleToggle 启用/禁用规则。
func CommandRuleToggle(id uint, enable bool) error {
	repo := cmdrepo.New()
	old, err := repo.GetRule(id)
	if err != nil {
		return ErrRuleNotFound
	}
	old.Enable = enable
	if err := repo.UpdateRule(old); err != nil {
		return err
	}
	invalidateMatcher()
	return nil
}

// CommandHitList 分页查询命令审计记录。
func CommandHitList(q *bastiondata.CommandQuery) ([]*bastiondata.CommandHit, int64, error) {
	if q == nil {
		q = &bastiondata.CommandQuery{}
	}
	q.Normalize()
	q.Keyword = strings.TrimSpace(q.Keyword)
	return cmdrepo.New().ListHits(q)
}

// CommandHitBySession 某会话的命令流水（会话详情回看）。
func CommandHitBySession(sessionID string) ([]*bastiondata.CommandHit, error) {
	if strings.Compare(strings.TrimSpace(sessionID), ``) == 0 {
		return nil, berrors.ErrInvalidInput
	}
	return cmdrepo.New().SessionHits(sessionID, 0)
}

// CommandRuleSeed 首次启动播种预置规则（表非空则跳过）。
func CommandRuleSeed() {
	repo := cmdrepo.New()
	n, err := repo.CountRules()
	if err != nil {
		logger.Warn(`统计敏感命令规则失败（跳过播种）`, zap.Error(err))
		return
	}
	if n > 0 {
		return
	}
	now := util.ToUint(time.Now().Unix())
	rows := defaultCommandRules()
	for _, r := range rows {
		r.Action = `block`
		r.Enable = false // 默认不拦：开关权交给人
		r.Builtin = true
		r.Created, r.Updated = now, now
	}
	if err := repo.SeedRules(rows); err != nil {
		logger.Warn(`播种预置敏感命令规则失败`, zap.Error(err))
		return
	}
	logger.Info(`已播种预置敏感命令规则`, zap.Int(`count`, len(rows)))
}
