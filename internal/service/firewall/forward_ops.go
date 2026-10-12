// forward_ops.go 端口转发的状态、列表、增删与本机判断。
package firewall

import (
	"fmt"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ensureWritable 端口转发的写操作前置检查：权限不足就不下发命令。
// 端口转发最终落在 iptables / nftables 上，权限要求与防火墙规则一致。
func (s *ForwardService) ensureWritable() error {
	perm := FirewallSvc.permissionForwards()
	sentinel := permissionSentinel(perm)
	if sentinel == nil {
		return nil
	}
	return fmt.Errorf(`%w: %s`, sentinel, perm.Reason)
}

// Status 返回端口转发后端与初始化、内核转发状态（不可用时返回状态而非错误）。
func (s *ForwardService) Status() (*firewalldata.ForwardStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &firewalldata.ForwardStatus{Supported: true}
	m, err := s.manager(``)
	if err != nil {
		st.Message = `未检测到 iptables / nftables，无法使用端口转发`
		return st, nil
	}
	st.Backend = string(m.Kind())
	st.Available = true
	st.IPForward = s.ipForwardEnabled()
	st.Enabled = m.Ensured()
	switch {
	case !st.Enabled:
		st.Message = `转发结构未初始化，添加规则时将自动初始化`
	case !st.IPForward:
		st.Message = `转发到其他服务器需开启内核转发，添加规则时将自动开启`
	default:
		st.Message = `端口转发已就绪`
	}
	return st, nil
}

// List 查询转发规则列表（结构未初始化 / 被外部清空时返回空列表）。
//
// 不做 Ensured() 前置拦截：结构校验（链/跳转完整）即使失败，只要链里
// 仍存在规则就应该展示，避免「规则明明在，列表却空白」的假象；
// 「结构不存在」由各后端 List 自己归一化为空列表。
func (s *ForwardService) List(backend string) ([]*firewalldata.PortForward, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.manager(backend)
	if err != nil {
		return nil, err
	}
	return m.List()
}

// Add 新增端口转发（自动初始化结构、按需开启内核转发并持久化）。
func (s *ForwardService) Add(opt *firewalldata.PortForwardOption) error {
	trimForwardOption(opt)
	if err := validateForwardOption(opt); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureWritable(); err != nil {
		logger.Warn(`新增端口转发被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	local := s.isLocal(opt.DstIP)
	m, err := s.manager(opt.Backend)
	if err != nil {
		return err
	}
	if err = m.Ensure(); err != nil {
		return err
	}
	if !local && !s.ipForwardEnabled() {
		if err = s.enableIPForward(); err != nil {
			logger.Warn(`开启内核转发失败`, zap.Error(err))
		}
	}
	if err = m.Add(opt, local); err != nil {
		logger.Error(`新增端口转发失败`, zap.Any(`opt`, opt), zap.Error(err))
		return err
	}
	if err = m.Persist(); err != nil {
		logger.Warn(`端口转发规则持久化失败（运行时已生效，重启后可能丢失）`, zap.Error(err))
	}
	logger.Info(`新增端口转发成功`, zap.String(`token`, forwardToken(opt, local)))
	return nil
}

// Remove 删除端口转发及其配套规则并持久化。
func (s *ForwardService) Remove(backend string, f *firewalldata.PortForward) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureWritable(); err != nil {
		logger.Warn(`删除端口转发被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	m, err := s.manager(backend)
	if err != nil {
		return err
	}
	if err = m.Remove(f); err != nil {
		logger.Error(`删除端口转发失败`, zap.String(`id`, f.ID), zap.Error(err))
		return err
	}
	if err = m.Persist(); err != nil {
		logger.Warn(`端口转发持久化失败`, zap.Error(err))
	}
	return nil
}

// isLocal 判断目标是否为本机（空 / 回环 / 本机网卡地址）。
func (s *ForwardService) isLocal(dstIP string) bool {
	ip := strings.TrimSpace(dstIP)
	if ip == `` || ip == `127.0.0.1` || ip == `::1` {
		return true
	}
	for hostIP := range s.hostIPSet() {
		if hostIP == ip {
			return true
		}
	}
	return false
}

// hostIPSet 读取本机非回环地址集合。
func (s *ForwardService) hostIPSet() map[string]bool {
	set := map[string]bool{}
	out, err := s.runnerLocked().Output(`hostname`, `-I`)
	if err == nil {
		for _, ip := range strings.Fields(out) {
			set[ip] = true
		}
	}
	return set
}

// trimForwardOption 去除入参各字段首尾空白。
func trimForwardOption(opt *firewalldata.PortForwardOption) {
	opt.Protocol = strings.TrimSpace(opt.Protocol)
	opt.SrcPort = strings.TrimSpace(opt.SrcPort)
	opt.DstIP = strings.TrimSpace(opt.DstIP)
	opt.DstPort = strings.TrimSpace(opt.DstPort)
	opt.InIface = strings.TrimSpace(opt.InIface)
	opt.Remark = strings.TrimSpace(opt.Remark)
	opt.Backend = strings.TrimSpace(opt.Backend)
}
