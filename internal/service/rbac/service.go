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
	"time"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
)

// Service RBAC 服务。
type Service struct {
	repo       *rbacrepo.Repo             // 角色/策略仓储
	enforcer   *auth.Enforcer             // Casbin 执行器（策略常驻内存）
	mu         sync.RWMutex               // 保护 enforcer 的策略重载
	ready      bool                       // 策略是否成功装载；false 时一律拒绝
	rolesCache map[string]*roleCacheEntry // 用户名 → 角色集合缓存
}

type roleCacheEntry struct {
	roles []string
	at    time.Time
}

const roleCacheTTL = 5 * time.Minute

// New 创建 RBAC 服务并完成内置角色初始化与策略装载。
//
// 失败时返回 error；调用方应把「RBAC 初始化失败」视为启动失败，不能带着
// 未装载策略的执行器继续对外服务（那会退化成全量放行或全量拒绝）。
func New() (*Service, error) {
	r := rbacrepo.New()
	if _, err := r.EnsureAdminRole(); err != nil {
		return nil, fmt.Errorf(`初始化内置管理员角色失败: %w`, err)
	}
	e, err := auth.NewEnforcer(nil)
	if err != nil {
		return nil, err
	}
	s := &Service{repo: r, enforcer: e, rolesCache: map[string]*roleCacheEntry{}}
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
	s.rolesCache = map[string]*roleCacheEntry{}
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

// cachedRoles 返回用户的角色集合（带短 TTL 缓存）；失败返回空。
func (s *Service) cachedRoles(username string) ([]string, error) {
	now := time.Now()
	s.mu.RLock()
	entry, ok := s.rolesCache[username]
	ready := s.ready
	s.mu.RUnlock()
	if !ready {
		return nil, fmt.Errorf(`RBAC 策略未就绪`)
	}
	if ok && now.Sub(entry.at) < roleCacheTTL {
		return append([]string(nil), entry.roles...), nil
	}
	roles, err := s.repo.RoleNamesForUser(username)
	if err != nil {
		return nil, err
	}
	if roles == nil {
		roles = []string{}
	}
	s.mu.Lock()
	if s.ready {
		s.rolesCache[username] = &roleCacheEntry{roles: append([]string(nil), roles...), at: now}
	}
	s.mu.Unlock()
	return roles, nil
}

// AuthorizeInfo 一次完成授权判定并返回用户角色，供中间件避免重复查库。
func (s *Service) AuthorizeInfo(username, resource, action string) (bool, []string) {
	if s == nil || strings.Compare(strings.TrimSpace(username), ``) == 0 || strings.Compare(resource, ``) == 0 {
		return false, []string{}
	}
	action = NormalizeAction(action)
	roles, err := s.cachedRoles(username)
	if err != nil || len(roles) == 0 {
		return false, []string{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.ready || s.enforcer == nil {
		return false, roles
	}
	for _, role := range roles {
		ok, eerr := s.enforcer.Can(role, resource, action)
		if eerr != nil {
			continue
		}
		if ok {
			return true, roles
		}
	}
	return false, roles
}

// Authorize 判断用户对资源域/动作是否放行。
func (s *Service) Authorize(username, resource, action string) bool {
	ok, _ := s.AuthorizeInfo(username, resource, action)
	return ok
}

// RolesForUser 返回用户角色名，用于 /user/info、审计与上下文展示。
func (s *Service) RolesForUser(username string) []string {
	if s == nil || strings.Compare(strings.TrimSpace(username), ``) == 0 {
		return []string{}
	}
	roles, err := s.cachedRoles(username)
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
