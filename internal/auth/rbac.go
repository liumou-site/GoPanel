// 权限控制（casbin RBAC）。
//
// 本文件只负责 Casbin 模型与执行器；策略的持久化、角色装载与业务授权
// 在 internal/service/rbac，路由侧由 internal/middleware.Authz 强制执行。
// 模型按「资源域 + 动作」判定，不使用 URL 路径匹配：资源域由路由前缀归一化，
// 动作按 HTTP 方法归一化为 read / write，避免每条路由单独维护一份路径表。
package auth

import (
	"fmt"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"github.com/casbin/casbin/v3/persist"
)

// rbacModel RBAC 模型（含角色继承，无 domain）。
//
// p.sub 既可以直接等于角色名，也可以经 g 角色继承命中；
// p.obj / p.act 为 * 时表示通配。
const rbacModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = (r.sub == p.sub || g(r.sub, p.sub)) && (p.obj == "*" || keyMatch2(r.obj, p.obj)) && (p.act == "*" || r.act == p.act)
`

// Enforcer 封装 casbin 执行器。
type Enforcer struct {
	// Enforcer casbin 原生执行器（提供 Enforce / AddPolicy 等方法）
	*casbin.Enforcer
}

// NewEnforcer 创建 RBAC 执行器。
// adapter 为策略存储（nil 时使用内存适配器）；本项目的策略由 service/rbac
// 从数据库装载到内存执行器，故装配时传 nil，再调用 Reload 写入策略。
func NewEnforcer(adapter persist.Adapter) (*Enforcer, error) {
	m, err := model.NewModelFromString(rbacModel)
	if err != nil {
		return nil, fmt.Errorf("加载 RBAC 模型失败: %w", err)
	}
	var e *casbin.Enforcer
	if adapter == nil {
		e, err = casbin.NewEnforcer(m)
	} else {
		e, err = casbin.NewEnforcer(m, adapter)
	}
	if err != nil {
		return nil, fmt.Errorf("初始化 RBAC 执行器失败: %w", err)
	}
	return &Enforcer{e}, nil
}

// Can 判断角色/用户是否有权执行操作。
// sub=角色或用户, obj=资源域（支持 keyMatch2 通配）, act=动作。
func (e *Enforcer) Can(sub, obj, act string) (bool, error) {
	return e.Enforce(sub, obj, act)
}
