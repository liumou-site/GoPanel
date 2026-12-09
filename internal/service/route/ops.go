// ops.go 路由与策略路由的写操作（新增 / 删除）。
//
// 写流程固定为「校验 → 权限检查 → 下发 ip 命令 → 按需持久化」：
//   - 命令失败即中止并原样回报内核错误（不吞错，用户要的是真实原因）；
//   - 持久化失败不影响已生效的运行时路由，但会明确告知「重启后会丢」。
package route

import (
	"fmt"
	"os"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ensureWritable 写操作前置检查：权限不足直接拒绝，不下发命令。
func (s *Service) ensureWritable() error {
	if !s.available() {
		return ErrNotAvailable
	}
	perm := s.Permission()
	if perm.CanWrite {
		return nil
	}
	reason := perm.Reason
	if strings.Compare(reason, ``) == 0 {
		reason = permReadOnly
	}
	if perm.CanRead {
		return fmt.Errorf(`%w: %s`, ErrReadOnly, reason)
	}
	return fmt.Errorf(`%w: %s`, ErrPermission, reason)
}

// Add 新增静态路由（并可写入系统配置持久化）。
func (s *Service) Add(req *routedata.CreateRequest) error {
	if err := validateCreate(req); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureWritable(); err != nil {
		logger.Warn(`新增路由被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	args := routeArgs(req)
	if _, err := s.runnerLocked().RunLogged(`新增路由`, `ip`, args...); err != nil {
		return err
	}
	logger.Info(`新增路由成功`,
		zap.String(`destination`, req.Destination),
		zap.String(`gateway`, req.Gateway),
		zap.String(`table`, req.Table),
	)
	if !req.Persist {
		return nil
	}
	if err := persistRoute(req); err != nil {
		// 运行时已生效，持久化失败只告警：把「重启后会丢」如实告诉用户。
		logger.Warn(`路由持久化失败（运行时已生效，重启后会丢失）`, zap.Error(err))
		return fmt.Errorf(`路由已生效，但写入系统配置失败（重启后会丢失）：%w`, err)
	}
	return nil
}

// Remove 删除静态路由（并可按需从系统配置中移除）。
func (s *Service) Remove(req *routedata.DeleteRequest) error {
	if err := validateDelete(req); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureWritable(); err != nil {
		logger.Warn(`删除路由被拒：权限不足`, zap.String(`reason`, err.Error()))
		return err
	}
	args := deleteRouteArgs(req)
	if _, err := s.runnerLocked().RunLogged(`删除路由`, `ip`, args...); err != nil {
		return err
	}
	logger.Info(`删除路由成功`,
		zap.String(`destination`, req.Destination),
		zap.String(`table`, req.Table),
	)
	if !req.Persist {
		return nil
	}
	if err := unpersistRoute(req); err != nil {
		logger.Warn(`路由配置清理失败（运行时已删除，配置文件仍留有一行）`, zap.Error(err))
		return fmt.Errorf(`路由已删除，但系统配置清理失败：%w`, err)
	}
	return nil
}

// routeArgs 拼装 `ip route add` 参数。
func routeArgs(req *routedata.CreateRequest) []string {
	args := []string{familyFlag(req.Family), `route`, `add`, req.Destination}
	if strings.Compare(req.Table, ``) != 0 && strings.Compare(req.Table, routedata.TableMain) != 0 {
		args = append(args, `table`, req.Table)
	}
	if strings.Compare(req.Gateway, ``) != 0 {
		args = append(args, `via`, req.Gateway)
	}
	if req.OnLink {
		args = append(args, `onlink`)
	}
	if strings.Compare(req.Device, ``) != 0 {
		args = append(args, `dev`, req.Device)
	}
	if req.Metric > 0 {
		args = append(args, `metric`, itoa(req.Metric))
	}
	return args
}

// deleteRouteArgs 拼装 `ip route del` 参数（同目标多条路由时用网关/网卡精确定位）。
func deleteRouteArgs(req *routedata.DeleteRequest) []string {
	args := []string{familyFlag(req.Family), `route`, `del`, req.Destination}
	if strings.Compare(req.Table, ``) != 0 && strings.Compare(req.Table, routedata.TableMain) != 0 {
		args = append(args, `table`, req.Table)
	}
	if strings.Compare(req.Gateway, ``) != 0 {
		args = append(args, `via`, req.Gateway)
	}
	if strings.Compare(req.Device, ``) != 0 {
		args = append(args, `dev`, req.Device)
	}
	return args
}

// fileExists 判断文件是否存在（持久化写入前的存在性检查）。
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// trimComment 去掉行内注释（持久化配置回写时用于比对原始行）。
func trimComment(line string) string {
	if idx := strings.Index(line, `#`); idx >= 0 {
		return strings.TrimSpace(line[:idx])
	}
	return strings.TrimSpace(line)
}
