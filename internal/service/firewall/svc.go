package firewall

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// envFirewallBackend 强制指定防火墙实现（自动探测结果不符合预期时使用）
const envFirewallBackend = `GOPANEL_FIREWALL_BACKEND`

// FirewallService 操作系统防火墙管理服务。
//
// 自动探测主机上启用的防火墙实现（firewalld / ufw / nftables / iptables），
// 并向上层提供统一的状态查询、规则增删查与启停能力。
//
// 部署形态：GoPanel 仅支持二进制宿主机安装，面板直接运行在本机，
// 防火墙命令一律在本机执行，无容器 / nsenter 适配。
type FirewallService struct {
	mu        sync.Mutex           // 互斥锁，保护探测缓存
	runner    *Runner              // 命令执行器（惰性创建）
	detected  *firewalldata.Status // 最近一次探测结果（缓存）
	checkedAt time.Time            // 探测结果缓存时刻
}

// FirewallSvc 单例
var FirewallSvc = &FirewallService{}

// firewallCacheTTL 探测结果缓存时长（避免每次请求都执行多条外部命令）
const firewallCacheTTL = 10 * time.Second

// runnerLocked 返回命令执行器（惰性创建）
func (s *FirewallService) runnerLocked() *Runner {
	if s.runner == nil {
		s.runner = NewRunner()
	}
	return s.runner
}

// env 返回执行环境信息（二进制宿主机安装：直接管理本机防火墙）。
func (s *FirewallService) env(_ *Runner) *firewalldata.Environment {
	hostname, _ := os.Hostname()
	return &firewalldata.Environment{
		Hostname: hostname,
		Hint:     `当前运行在宿主机上，直接管理本机防火墙，无需额外配置`,
	}
}

// Status 返回防火墙状态（带短时缓存）
func (s *FirewallService) Status() (*firewalldata.Status, *firewalldata.Environment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	runner := s.runnerLocked()
	env := s.env(runner)

	// 强制指定实现时直接探测该实现
	if forced := strings.TrimSpace(os.Getenv(envFirewallBackend)); strings.Compare(forced, ``) != 0 {
		detector := NewDetector(runner)
		status := detector.DetectForced(forced)
		status.Detected = fmt.Sprintf(`强制指定: %s`, forced)
		return status, env, nil
	}
	if s.detected != nil && time.Since(s.checkedAt) < firewallCacheTTL {
		return s.detected, env, nil
	}
	status := NewDetector(runner).Detect()
	s.detected = status
	s.checkedAt = time.Now()
	if strings.Compare(status.Backend, ``) != 0 && strings.Compare(status.Backend, string(BackendNone)) != 0 {
		logger.Debug(`防火墙探测完成`,
			zap.String(`backend`, status.Backend),
			zap.Bool(`enabled`, status.Enabled),
		)
	}
	return status, env, nil
}

// Permission 返回防火墙命令的权限检测结果（只读探测，不修改任何配置）。
func (s *FirewallService) Permission() (*firewalldata.Permission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	impl, err := s.backendLocked(``)
	if err != nil {
		// 无可用实现时也照常报权限（此时没有任何命令会下发），
		// 探测回调给 nil：没有实现可读，只按进程身份判定
		return s.detectPermission(nil), nil
	}
	return s.detectPermission(func() []*firewalldata.Rule { return s.runtimeRules(impl) }), nil
}

// InvalidateCache 清空探测缓存（启停等操作后调用，保证状态实时）
func (s *FirewallService) InvalidateCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detected = nil
}

// ListRules 查询规则列表（backend 为空表示当前探测到的实现）。
//
// 列表同时给出每条规则的生效状态：规则既可能只落在持久化配置里，
// 也可能因为防火墙服务没启用而完全不拦流量（见 status.go）。
func (s *FirewallService) ListRules(backend string, req *RuleQuery) ([]*firewalldata.Rule, error) {
	impl, err := s.backend(backend)
	if err != nil {
		return nil, err
	}
	rules, err := impl.List(req)
	if err != nil {
		logger.Warn(`查询防火墙规则失败`, zap.String(`backend`, string(impl.Kind())), zap.Error(err))
		return nil, err
	}
	status, _, statusErr := s.Status()
	if statusErr == nil {
		applyRuleStatus(status, rules, s.persistedRules(impl), s.runtimeRules(impl))
	}
	return rules, nil
}

// AddRule 新增规则
func (s *FirewallService) AddRule(backend string, opt *CreateRuleOption) error {
	if err := validateCreateOption(opt); err != nil {
		return err
	}
	impl, err := s.backend(backend)
	if err != nil {
		return err
	}
	// 权限不足直接拒绝：不发命令，避免「命令成功但作用错对象」这类更坏的结局
	if err := s.ensureWritable(impl); err != nil {
		logger.Warn(`新增防火墙规则被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	if err := impl.Add(opt); err != nil {
		logger.Error(`新增防火墙规则失败`,
			zap.String(`backend`, string(impl.Kind())), zap.Any(`rule`, opt), zap.Error(err))
		return err
	}
	logger.Info(`新增防火墙规则成功`,
		zap.String(`backend`, string(impl.Kind())),
		zap.String(`action`, opt.Action),
		zap.String(`port`, opt.Port),
		zap.String(`source`, opt.Source),
	)
	return nil
}

// RemoveRule 删除规则
func (s *FirewallService) RemoveRule(backend string, rule *firewalldata.Rule) error {
	if rule == nil || (strings.Compare(rule.ID, ``) == 0 && strings.Compare(rule.Raw, ``) == 0) {
		return ErrInvalidRuleID
	}
	impl, err := s.backend(backend)
	if err != nil {
		return err
	}
	if err := s.ensureWritable(impl); err != nil {
		logger.Warn(`删除防火墙规则被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	if err := impl.Remove(rule); err != nil {
		logger.Error(`删除防火墙规则失败`, zap.String(`id`, rule.ID), zap.Error(err))
		return err
	}
	logger.Info(`删除防火墙规则成功`, zap.String(`id`, rule.ID), zap.String(`port`, rule.Port))
	return nil
}

// Toggle 启停防火墙（action: enable / disable / restart）
func (s *FirewallService) Toggle(backend, action string) error {
	impl, err := s.backend(backend)
	if err != nil {
		return err
	}
	if err := s.ensureWritable(impl); err != nil {
		logger.Warn(`防火墙启停被拒：权限不足`, zap.String(`action`, action), zap.String(`reason`, err.Error()))
		return err
	}
	switch action {
	case `enable`:
		err = impl.Enable()
	case `disable`:
		err = impl.Disable()
	case `restart`:
		err = impl.Restart()
	default:
		return ErrUnsupported
	}
	if err != nil {
		logger.Error(`防火墙操作失败`,
			zap.String(`backend`, string(impl.Kind())), zap.String(`action`, action), zap.Error(err))
		return err
	}
	s.InvalidateCache()
	// 操作后立刻重新探测一次并写进日志：命令返回成功不等于状态真的变了
	//（关闭后仍显示已启用就是这种情况），把操作后的真实状态留在日志里便于定位
	status, _, statusErr := s.Status()
	if statusErr != nil {
		logger.Info(`防火墙操作成功`,
			zap.String(`backend`, string(impl.Kind())), zap.String(`action`, action))
		return nil
	}
	logger.Info(`防火墙操作成功`,
		zap.String(`backend`, string(impl.Kind())),
		zap.String(`action`, action),
		zap.Bool(`enabled`, status.Enabled),
		zap.String(`message`, status.Message),
	)
	if strings.Compare(action, `disable`) == 0 && status.Enabled {
		logger.Warn(`关闭防火墙后状态仍为已启用，请检查是否有其他工具重新接管`,
			zap.String(`backend`, status.Backend),
			zap.String(`enabled_by`, status.Message),
		)
	}
	return nil
}

// backend 解析目标实现（空值取当前探测结果）
