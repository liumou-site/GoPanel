// ufw_ops.go ufw 后端规则增删与启停。
package firewall

import (
	"fmt"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Add 新增规则：ufw allow/deny/reject [proto] [port] [from src] [to dest]
//
// ufw 的规则一经写入即进入 /etc/ufw 下的配置，本身没有「仅本次运行」的概念，
// 因此用户关掉持久化开关时只能按持久规则写入，这里显式告警避免静默忽略。
func (b *ufwBackend) Add(opt *CreateRuleOption) error {
	args, err := ufwAddArgs(opt)
	if err != nil {
		return err
	}
	if !opt.Persist() {
		logger.Warn(`ufw 不支持仅本次运行的规则，已按持久规则写入`,
			zap.String(`port`, opt.Port), zap.String(`source`, opt.Source))
	}
	full := append([]string{`--force`}, args...)
	if _, err := b.runner.RunLogged(`新增 ufw 规则`, `ufw`, full...); err != nil {
		return err
	}
	return nil
}

// ufwAddArgs 组装 ufw 新增规则参数
func ufwAddArgs(opt *CreateRuleOption) ([]string, error) {
	verb, err := ufwVerb(opt.Action, opt.Direction)
	if err != nil {
		return nil, err
	}
	args := []string{verb}
	if opt.Port == `` && opt.Source == `` && opt.Dest == `` {
		return nil, fmt.Errorf(`端口、来源或目标地址至少填写一项`)
	}
	if opt.Protocol != `` && opt.Protocol != `any` {
		args = append(args, `proto`, opt.Protocol)
	}
	if opt.Source != `` {
		args = append(args, `from`, opt.Source)
	}
	if opt.Dest != `` {
		args = append(args, `to`, opt.Dest)
	}
	if opt.Port != `` {
		args = append(args, `port`, opt.Port)
	}
	if opt.Remark != `` {
		args = append(args, `comment`, opt.Remark)
	}
	return args, nil
}

// ufwVerb 把动作 / 方向映射为 ufw 子命令
func ufwVerb(action, direction string) (string, error) {
	switch Action(action) {
	case ActionAllow:
		if Direction(direction) == DirectionOut {
			return `allow`, nil
		}
		return `allow`, nil
	case ActionDeny:
		return `deny`, nil
	case ActionReject:
		return `reject`, nil
	default:
		return ``, fmt.Errorf(`不支持的动作: %s`, action)
	}
}

// Remove 按编号删除规则
func (b *ufwBackend) Remove(rule *firewalldata.Rule) error {
	if rule.ID == `` {
		return ErrInvalidRuleID
	}
	_, err := b.runner.Output(`ufw`, `--force`, `delete`, rule.ID)
	return err
}

// Enable 启用 ufw（--force 跳过交互确认）
func (b *ufwBackend) Enable() error {
	_, err := b.runner.RunLogged(`启用 ufw`, `ufw`, `--force`, `enable`)
	return err
}

// Disable 禁用 ufw
func (b *ufwBackend) Disable() error {
	_, err := b.runner.RunLogged(`禁用 ufw`, `ufw`, `--force`, `disable`)
	return err
}

// Restart 重启 ufw（ufw 无 restart 子命令，reload 等效）
func (b *ufwBackend) Restart() error {
	_, err := b.runner.RunLogged(`重载 ufw`, `ufw`, `--force`, `reload`)
	return err
}
