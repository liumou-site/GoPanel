// 权限控制（casbin RBAC）。
//
// ⚠️ 现状（ISSUE #213 第 21 条）：本文件的 Enforcer 已完整实现（角色继承 /
// keyMatch2 / 策略持久化接口），但**尚未接入路由中间件** —— 除本文件定义外，
// 全仓无 Enforcer 调用点，server.go 的装配处仍是 TODO。
// 其安全含义：当前**任何已登录用户都拥有全部 /api 权限**，不存在越权隔离。
//
// 接入需要三件事（未在本期完成，避免半成品中间件造成误拦截或假安全）：
//  1. internal/middleware 增加 Authz 中间件（Enforcer.Enforce(role, path, method)）；
//  2. 路由 → 权限映射表（资源 + 动作）；
//  3. nging_user_role / nging_user_role_permission 表的策略装载。
//
// 在此之前请把部署形态当作「单管理员信任域」，不要给非受信用户开账号。
package auth

import (
	"fmt"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/casbin/casbin/v2/persist"
	"github.com/casbin/casbin/v2/util"
)

// rbacModel RBAC 模型（含角色继承，无 domain）。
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
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && regexMatch(r.act, p.act)
`

// Enforcer 封装 casbin 执行器。
type Enforcer struct {
	// Enforcer casbin 原生执行器（提供 Enforce / AddPolicy 等方法）
	*casbin.Enforcer
}

// NewEnforcer 创建 RBAC 执行器。
// adapter 为策略存储（nil 时使用内存适配器）；
// 生产环境建议 file 适配器（policy.csv）或 DB 适配器。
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
	e.AddFunction("keyMatch2", util.KeyMatch2Func)
	return &Enforcer{e}, nil
}

// Can 判断角色/用户是否有权执行操作。
// sub=角色或用户, obj=资源（支持 keyMatch2 通配）, act=动作。
func (e *Enforcer) Can(sub, obj, act string) (bool, error) {
	return e.Enforce(sub, obj, act)
}
