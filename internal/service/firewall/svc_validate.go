// svc_validate.go 防火墙服务后端选择与入参校验。
package firewall

import (
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

func (s *FirewallService) backend(kind string) (Manager, error) {
	if strings.Compare(kind, ``) == 0 {
		// 空值取当前探测结果（Status 自带短时缓存，重复调用不会重复探测）
		status, _, err := s.Status()
		if err != nil {
			return nil, err
		}
		kind = status.Backend
	}
	return s.backendLocked(kind)
}

// backendLocked 在已知实现标识的前提下构造后端（不触发探测，供已持锁的调用方使用）。
func (s *FirewallService) backendLocked(kind string) (Manager, error) {
	if strings.Compare(kind, ``) == 0 {
		detected := s.detected
		if detected == nil {
			detected = NewDetector(s.runnerLocked()).Detect()
			s.detected = detected
		}
		kind = detected.Backend
	}
	if strings.Compare(kind, ``) == 0 || strings.Compare(kind, string(BackendNone)) == 0 {
		return nil, ErrNotAvailable
	}
	if !IsSupported(kind) {
		return nil, ErrUnsupported
	}
	return NewBackend(s.runnerLocked(), kind)
}

// FirewallBackends 返回支持的防火墙实现列表（含当前环境是否已安装）
func FirewallBackends() []*firewalldata.BackendOption {
	list := []*firewalldata.BackendOption{
		{Value: string(BackendFirewalld), Label: `firewalld`, OS: `RHEL / CentOS / Rocky / Alma / openEuler / Fedora`},
		{Value: string(BackendUfw), Label: `ufw`, OS: `Ubuntu / Debian`},
		{Value: string(BackendNftables), Label: `nftables`, OS: `Debian 10+ / Ubuntu 20+ / 通用`},
		{Value: string(BackendIptables), Label: `iptables`, OS: `通用（兼容旧系统）`},
	}
	status, _, err := FirewallSvc.Status()
	if err != nil {
		return list
	}
	for _, item := range list {
		if strings.Compare(item.Value, status.Backend) == 0 {
			item.Label += `（当前）`
		}
	}
	return list
}

// validateCreateOption 校验新增规则参数
func validateCreateOption(opt *CreateRuleOption) error {
	if opt == nil {
		return ErrInvalidInput
	}
	switch Action(opt.Action) {
	case ActionAllow, ActionDeny, ActionReject:
	default:
		return ErrInvalidInput
	}
	if strings.Compare(opt.Port, ``) == 0 && strings.Compare(opt.Source, ``) == 0 && strings.Compare(opt.Dest, ``) == 0 {
		return ErrInvalidInput
	}
	if strings.Compare(opt.Port, ``) != 0 && !ValidPort(opt.Port) {
		return ErrInvalidInput
	}
	if !ValidAddress(opt.Source) || !ValidAddress(opt.Dest) {
		return ErrInvalidInput
	}
	return nil
}
