package servicemgr

// lifecycle.go 服务生命周期操作（systemd 全量管理操作，白名单校验）。

import (
	"fmt"
	"strings"

	servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
	"go.uber.org/zap"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
)

// SupportedActions 受支持的 systemd 操作清单
var SupportedActions = []string{`start`, `stop`, `restart`, `reload`, `enable`, `disable`}

// Action 对指定服务执行 systemd 操作。
//
// 服务名与操作均做白名单校验，杜绝命令注入；
// reload 失败时回退 restart（与 SSH 管理模块的容错策略一致）。
func (s *Service) Action(name, action string) error {
	entry := findEntry(strings.TrimSpace(name))
	if entry == nil {
		return fmt.Errorf(`%w: 服务 %s 不在管理清单内`, ErrNotFound, name)
	}
	return s.actionOf(entry, action)
}

// ActionByUnit 按 systemd unit 名执行操作（数据库纳管实例绑定的 unit 直达入口）。
func (s *Service) ActionByUnit(unit, action string) error {
	unit = strings.TrimSpace(unit)
	for _, entry := range catalog {
		for _, u := range entry.Units {
			if u == unit {
				return s.actionOf(entry, action)
			}
		}
	}
	return fmt.Errorf(`%w: unit %s 不在管理清单内`, ErrNotFound, unit)
}

// actionOf 对清单条目执行白名单校验后的生命周期操作。
//
// 运行形态路由：服务以 Docker 容器运行时走容器操作（systemd 单元不存在，
// systemctl 必然失败——线上实测 openresty 容器误走 systemctl enable 判红），
// 否则走 systemd（reload 失败回退 restart）。
func (s *Service) actionOf(entry *servicemgrdata.Entry, action string) error {
	action = strings.TrimSpace(action)
	if !entry.ValidAction(action) {
		return fmt.Errorf(`%w: 不支持的操作 %s（仅支持 %s）`, ErrInvalidInput, action, strings.Join(SupportedActions, `/`))
	}
	if c := s.actionTargetContainer(entry); c != nil {
		return s.containerActionOf(entry, c, action)
	}
	if !s.hasSystemd() {
		return ErrNotAvailable
	}
	unit := s.resolveUnit(entry.Units)
	if unit == `` {
		unit = entry.Units[0]
	}
	actions := []string{action}
	if action == `reload` {
		actions = append(actions, `restart`) // 部分服务不支持热重载，失败时回退 restart
	}
	var lastErr error
	for _, act := range actions {
		logger.Info(`执行服务生命周期操作`,
			zap.String(`service`, entry.Name), zap.String(`unit`, unit), zap.String(`action`, act))
		if out, _, err := s.run(`systemctl`, act, unit); err != nil {
			lastErr = fmt.Errorf(`systemctl %s %s 失败: %s`, act, unit, firstNonEmpty(out, err.Error()))
			logger.Error(`服务生命周期操作失败`,
				zap.String(`service`, entry.Name), zap.String(`unit`, unit),
				zap.String(`action`, act), zap.Error(lastErr))
			continue
		}
		return nil
	}
	return lastErr
}

// actionTargetContainer 服务当前应接管生命周期操作的容器
// （判定口径与 detectConfig 一致：本机已有原生安装时仅运行中的容器算容器形态）
func (s *Service) actionTargetContainer(entry *servicemgrdata.Entry) *container.Summary {
	items := s.listAllContainers()
	matched := selectContainer(matchContainers(items, entry.ImageHints), ``)
	if matched == nil {
		return nil
	}
	preferNative := s.binPath(entry.Binaries) != `` || s.resolveUnit(entry.Units) != ``
	if matched.State != `running` && preferNative {
		return nil
	}
	return matched
}

// containerActionOf 容器形态操作映射：
//
//	start / stop / restart → 容器生命周期
//	reload                 → restart（容器无热重载语义）
//	enable / disable       → 重启策略 always / no（即容器语义的「开机自启」）
func (s *Service) containerActionOf(entry *servicemgrdata.Entry, c *container.Summary, action string) error {
	switch action {
	case `reload`:
		action = `restart`
	case `enable`, `disable`:
		logContainerAction(entry.Name, c.ID, action)
		if err := s.containerSetRestart(c.ID, action == `enable`); err != nil {
			logger.Error(`服务生命周期操作失败（容器）`,
				zap.String(`service`, entry.Name), zap.String(`container`, c.ID),
				zap.String(`action`, action), zap.Error(err))
			return fmt.Errorf(`容器重启策略设置失败: %w`, err)
		}
		return nil
	}
	logContainerAction(entry.Name, c.ID, action)
	if err := s.containerLifecycle(c.ID, action); err != nil {
		logger.Error(`服务生命周期操作失败（容器）`,
			zap.String(`service`, entry.Name), zap.String(`container`, c.ID),
			zap.String(`action`, action), zap.Error(err))
		return fmt.Errorf(`容器 %s 失败: %w`, action, err)
	}
	return nil
}

// firstNonEmpty 返回首个非空字符串
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != `` {
			return strings.TrimSpace(v)
		}
	}
	return ``
}
