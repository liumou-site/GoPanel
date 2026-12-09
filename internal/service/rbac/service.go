// Package rbac 正式 RBAC 业务服务：角色初始化、策略装载与授权判定。
//
// 装配顺序：store.Migrate 建表 → service.New 确保 admin 角色/权限 →
// 从数据库装载策略到 Casbin 内存执行器 → middleware.Authz 在每个登录态
// 请求上执行「资源域 + 读/写动作」判定。授权失败默认拒绝（fail-closed）。
package rbac

import (
	"fmt"
	"strings"
	"sync"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
)

// Service RBAC 服务。
type Service struct {
	repo     *rbacrepo.Repo // 角色/策略仓储
	enforcer *auth.Enforcer // Casbin 执行器（策略常驻内存）
	mu       sync.RWMutex   // 保护 enforcer 的策略重载
	ready    bool           // 策略是否成功装载；false 时一律拒绝
}

// New 创建 RBAC 服务并完成内置角色初始化与策略装载。
//
// 失败时返回 error；调用方应把「RBAC 初始化失败」视为启动失败，不能带着
// 未装载策略的执行器继续对外服务（那会退化成全量放行或全量拒绝）。
func New() (*Service, error) {
	r := rbacrepo.New()
	if _, err := r.EnsureAdminRole(); err != nil {
		return nil, fmt.Errorf(`初始化内置管理员角色失败: %w`, err)
	}
	// 升级存量库：没有 auth_user_role 记录的账号补 admin，避免升级后全部 403。
	// 新增账号必须显式绑定角色；安装向导创建的首个账号在 CreateFounder 内绑定。
	if _, err := r.AssignUnassignedUsersToAdmin(); err != nil {
		return nil, fmt.Errorf(`补齐存量用户角色失败: %w`, err)
	}
	e, err := auth.NewEnforcer(nil)
	if err != nil {
		return nil, err
	}
	s := &Service{repo: r, enforcer: e}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	s.ready = true
	return s, nil
}

// Ready 报告策略是否已成功装载。
func (s *Service) Ready() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ready
}

// Reload 从数据库重新装载全部角色权限与角色继承关系。
//
// 角色/权限变更后调用；重载期间读锁保护，避免请求看到半套策略。
func (s *Service) Reload() error {
	if s == nil {
		return fmt.Errorf(`RBAC 服务未初始化`)
	}
	// 先降级 ready 再读数据库：读取阶段出错时也必须停留在 fail-closed，
	// 不能让旧策略继续对外放行。降级只改标志位，不提前清空策略，避免
	// 读库失败时把可用策略也丢掉；成功装载后再整体替换。
	s.mu.Lock()
	s.ready = false
	s.mu.Unlock()
	policies, err := s.repo.LoadPolicies()
	if err != nil {
		return fmt.Errorf(`读取角色权限失败: %w`, err)
	}
	groups, err := s.repo.LoadRoleGroups()
	if err != nil {
		return fmt.Errorf(`读取角色继承失败: %w`, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enforcer.ClearPolicy()
	for _, p := range policies {
		if _, err = s.enforcer.AddPolicy(p.RoleName, p.Resource, p.Action); err != nil {
			return fmt.Errorf(`装载角色权限失败（%s/%s/%s）: %w`, p.RoleName, p.Resource, p.Action, err)
		}
	}
	for _, g := range groups {
		if _, err = s.enforcer.AddGroupingPolicy(g.Child, g.Parent); err != nil {
			return fmt.Errorf(`装载角色继承失败（%s → %s）: %w`, g.Child, g.Parent, err)
		}
	}
	s.ready = true
	return nil
}

// Authorize 判断用户对资源域/动作是否放行。
//
// 用户可绑定多个角色，任一角色命中即放行；角色继承由 Casbin g 关系处理。
// 未绑定角色、策略未装载、查询失败一律拒绝（fail-closed）。
func (s *Service) Authorize(username, resource, action string) bool {
	if s == nil || strings.Compare(strings.TrimSpace(username), ``) == 0 || strings.Compare(resource, ``) == 0 {
		return false
	}
	action = NormalizeAction(action)
	roles, err := s.repo.RoleNamesForUser(username)
	if err != nil || len(roles) == 0 {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.ready || s.enforcer == nil {
		return false
	}
	for _, role := range roles {
		ok, eerr := s.enforcer.Can(role, resource, action)
		if eerr != nil {
			continue
		}
		if ok {
			return true
		}
	}
	return false
}

// RolesForUser 返回用户角色名，用于 /user/info、审计与上下文展示。
//
// 注意：当前登录链路写入 CtxUserID 的值是「用户名」而不是数据库主键
// （TokenManager.Issue / SessionManager.SetUser / apikey.CreatedBy 同一口径）。
// RBAC 的绑定表按 user_id 落库，但查询时经 nging_user 关联到用户名。
func (s *Service) RolesForUser(username string) []string {
	if s == nil || strings.Compare(strings.TrimSpace(username), ``) == 0 {
		return []string{}
	}
	roles, err := s.repo.RoleNamesForUser(username)
	if err != nil || roles == nil {
		return []string{}
	}
	return roles
}

// NormalizeAction 把 HTTP 方法归一化为 RBAC 动作。
func NormalizeAction(method string) string {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case `GET`, `HEAD`, `OPTIONS`:
		return rbacdata.ActionRead
	default:
		return rbacdata.ActionWrite
	}
}

// ResourceForPath 从 /api 路由模板提取资源域。
//
// 规则：去掉 /api/ 前缀；manager 域取前两段（manager/container、
// manager/database 等），其余取第一段（dashboard、system、mcp ...）。
// 该口径是角色授权的稳定资源名，改变会导致既有角色策略失效，必须有测试钉住。
func ResourceForPath(fullPath string) string {
	path := strings.TrimSpace(fullPath)
	path = strings.TrimPrefix(path, `/api/`)
	path = strings.Trim(path, `/`)
	if strings.Compare(path, ``) == 0 {
		return ``
	}
	parts := strings.Split(path, `/`)
	if len(parts) >= 2 && strings.Compare(parts[0], `manager`) == 0 {
		return `manager/` + parts[1]
	}
	return parts[0]
}

// EnsureAdminRole 暴露内置管理员角色初始化（安装向导创建账号时用）。
func EnsureAdminRole() error {
	_, err := rbacrepo.New().EnsureAdminRole()
	return err
}

// AssignAdminByUsername 把账号加入内置管理员角色（安装向导创建账号时用）。
func AssignAdminByUsername(username string) error {
	return rbacrepo.New().AssignAdminByUsername(username)
}
