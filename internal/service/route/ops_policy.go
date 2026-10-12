// ops_policy.go 策略路由（ip rule）的写操作。
package route

import (
	"fmt"

	routedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/route"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// AddPolicy 新增策略路由（未指定优先级时自动取一个空档）。
func (s *Service) AddPolicy(req *routedata.PolicyCreateRequest) error {
	if err := validatePolicyCreate(req); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureWritable(); err != nil {
		logger.Warn(`新增策略路由被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	if req.Priority == 0 {
		req.Priority = s.nextPriorityLocked(req.Family)
	}
	args := policyArgs(`add`, req)
	if _, err := s.runnerLocked().RunLogged(`新增策略路由`, `ip`, args...); err != nil {
		return err
	}
	logger.Info(`新增策略路由成功`,
		zap.Int(`priority`, req.Priority),
		zap.String(`from`, req.From),
		zap.String(`table`, req.Table),
	)
	if !req.Persist {
		return nil
	}
	if err := persistPolicy(req); err != nil {
		logger.Warn(`策略路由持久化失败（运行时已生效，重启后会丢失）`, zap.Error(err))
		return fmt.Errorf(`策略路由已生效，但写入系统配置失败（重启后会丢失）：%w`, err)
	}
	return nil
}

// RemovePolicy 删除策略路由。
func (s *Service) RemovePolicy(req *routedata.PolicyDeleteRequest) error {
	if err := validatePolicyDelete(req); err != nil {
		return err
	}
	if req.Priority == 0 {
		return fmt.Errorf(`%w: 删除策略路由必须指定优先级`, ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureWritable(); err != nil {
		logger.Warn(`删除策略路由被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	args := deletePolicyArgs(req)
	if _, err := s.runnerLocked().RunLogged(`删除策略路由`, `ip`, args...); err != nil {
		return err
	}
	logger.Info(`删除策略路由成功`, zap.Int(`priority`, req.Priority))
	if !req.Persist {
		return nil
	}
	if err := unpersistPolicy(req); err != nil {
		logger.Warn(`策略路由配置清理失败（运行时已删除，配置文件仍留有一行）`, zap.Error(err))
		return fmt.Errorf(`策略路由已删除，但系统配置清理失败：%w`, err)
	}
	return nil
}

// policyArgs 拼装 `ip rule add` 参数。
func policyArgs(action string, req *routedata.PolicyCreateRequest) []string {
	args := []string{familyFlag(req.Family), `rule`, action}
	if action == `add` {
		args = append(args, `pref`, itoa(req.Priority))
	}
	if req.From != `` && req.From != `all` {
		args = append(args, `from`, req.From)
	}
	if req.To != `` && req.To != `all` {
		args = append(args, `to`, req.To)
	}
	if req.FwMark != `` {
		args = append(args, `fwmark`, req.FwMark)
	}
	args = append(args, `lookup`, req.Table)
	return args
}

// deletePolicyArgs 拼装 `ip rule del` 参数（优先级 + 条件，缺一不可精确匹配）。
func deletePolicyArgs(req *routedata.PolicyDeleteRequest) []string {
	args := []string{familyFlag(req.Family), `rule`, `del`, `pref`, itoa(req.Priority)}
	if req.From != `` && req.From != `all` {
		args = append(args, `from`, req.From)
	}
	if req.To != `` && req.To != `all` {
		args = append(args, `to`, req.To)
	}
	if req.FwMark != `` {
		args = append(args, `fwmark`, req.FwMark)
	}
	if req.Table != `` {
		args = append(args, `lookup`, req.Table)
	}
	return args
}

// nextPriorityLocked 取一个未被占用的优先级（从 1000 起往上找，避免与
// systemd-networkd / docker 等预先占用的号段冲突）。
func (s *Service) nextPriorityLocked(family string) int {
	used := map[int]bool{}
	for _, r := range s.Policies(family).List {
		used[r.Priority] = true
	}
	for p := 1000; p <= maxPriority; p++ {
		if !used[p] {
			return p
		}
	}
	return 1000
}
