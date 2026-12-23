// permissions.go API Key 的业务权限目录与授权判定。
//
// API Key 不再等价于创建人的完整登录态：它只能访问本文件列出的业务资源，
// 并且必须同时命中「Key 自带的资源/动作」与「创建人当前 RBAC」两套权限。
// 用户信息、系统设置、备份、升级、审计、节点接入与远程终端等能力不进入目录，
// 从设计上禁止 API Key 取得系统管理权限。
package apikey

import (
	"fmt"
	"strings"
)

// Permission 一个资源的动作集合；Actions 仅支持 read / write。
type Permission struct {
	Resource string   `json:"resource"`
	Actions  []string `json:"actions"`
}

// ScopeOption API Key 可授予的业务资源说明（供管理页直接渲染）。
type ScopeOption struct {
	Resource    string   `json:"resource"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Actions     []string `json:"actions"`
}

// scopeOptions 业务权限白名单。新增路由不会自动获得授权；遗漏即拒绝。
var scopeOptions = []ScopeOption{
	{Resource: `dashboard`, Label: `仪表盘概览`, Description: `只读查看资源统计与概览`, Actions: []string{`read`}},
	{Resource: `manager/container`, Label: `容器管理`, Description: `容器、镜像、网络与终端操作`, Actions: []string{`read`, `write`}},
	{Resource: `manager/file`, Label: `文件管理`, Description: `主机文件浏览、上传、下载与编辑`, Actions: []string{`read`, `write`}},
	{Resource: `manager/services`, Label: `服务管理`, Description: `服务状态、配置与启停`, Actions: []string{`read`, `write`}},
	{Resource: `manager/systemd`, Label: `系统服务`, Description: `systemd 单元状态与启停`, Actions: []string{`read`, `write`}},
	{Resource: `manager/database`, Label: `数据库管理`, Description: `数据库实例、查询与连接操作`, Actions: []string{`read`, `write`}},
	{Resource: `tasks`, Label: `任务中心`, Description: `任务列表、日志与结果`, Actions: []string{`read`, `write`}},
	{Resource: `cron`, Label: `计划任务`, Description: `定时任务与执行记录`, Actions: []string{`read`, `write`}},
	{Resource: `upstream`, Label: `上游管理`, Description: `上游节点、健康检查与配置`, Actions: []string{`read`, `write`}},
	{Resource: `proxy`, Label: `反向代理`, Description: `反向代理站点与规则`, Actions: []string{`read`, `write`}},
	{Resource: `firewall`, Label: `防火墙`, Description: `防火墙规则与策略`, Actions: []string{`read`, `write`}},
	{Resource: `port`, Label: `端口管理`, Description: `端口占用与监听操作`, Actions: []string{`read`, `write`}},
	{Resource: `route`, Label: `路由管理`, Description: `系统路由表操作`, Actions: []string{`read`, `write`}},
	{Resource: `waf`, Label: `WAF`, Description: `Web 应用防火墙规则`, Actions: []string{`read`, `write`}},
	{Resource: `virus`, Label: `病毒扫描`, Description: `扫描任务、命中记录与隔离区`, Actions: []string{`read`, `write`}},
	{Resource: `certificate`, Label: `证书管理`, Description: `证书申请、续期与部署`, Actions: []string{`read`, `write`}},
	{Resource: `dnsaccount`, Label: `DNS 账号`, Description: `DNS 服务商账号与解析记录`, Actions: []string{`read`, `write`}},
	{Resource: `store`, Label: `应用商店`, Description: `应用检索、安装与卸载`, Actions: []string{`read`, `write`}},
	{Resource: `assetpack`, Label: `资源包`, Description: `资源包上传与安装`, Actions: []string{`read`, `write`}},
	{Resource: `mcp`, Label: `MCP 外部工具`, Description: `允许外部 AI 通过 MCP 接入；write 允许调用 MCP 管理接口，仍受本 Key 业务权限限制`, Actions: []string{`read`, `write`}},
}

// Catalog 返回业务权限目录的副本，避免调用方修改进程内配置。
func Catalog() []ScopeOption {
	out := make([]ScopeOption, len(scopeOptions))
	for i, item := range scopeOptions {
		item.Actions = append([]string(nil), item.Actions...)
		out[i] = item
	}
	return out
}

// ValidatePermissions 校验并归一化 Key 权限：至少一项、资源必须在白名单内、
// 动作必须是该资源允许的 read/write，重复资源按目录顺序合并。
func ValidatePermissions(in []Permission) ([]Permission, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf(`至少选择一项业务权限`)
	}
	byResource := map[string]map[string]bool{}
	for _, item := range in {
		resource := strings.TrimSpace(item.Resource)
		opt, ok := scopeOption(resource)
		if !ok {
			return nil, fmt.Errorf(`不支持的业务资源: %s`, resource)
		}
		if len(item.Actions) == 0 {
			return nil, fmt.Errorf(`资源 %s 至少选择一个动作`, resource)
		}
		actions := byResource[resource]
		if actions == nil {
			actions = map[string]bool{}
			byResource[resource] = actions
		}
		for _, action := range item.Actions {
			action = strings.ToLower(strings.TrimSpace(action))
			if !contains(opt.Actions, action) {
				return nil, fmt.Errorf(`资源 %s 不支持动作 %s`, resource, action)
			}
			actions[action] = true
		}
	}
	out := make([]Permission, 0, len(byResource))
	for _, opt := range scopeOptions {
		actions := byResource[opt.Resource]
		if len(actions) == 0 {
			continue
		}
		ordered := make([]string, 0, len(actions))
		for _, action := range []string{`read`, `write`} {
			if actions[action] {
				ordered = append(ordered, action)
			}
		}
		out = append(out, Permission{Resource: opt.Resource, Actions: ordered})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(`至少选择一项业务权限`)
	}
	return out, nil
}

// PermissionsAllow 判断权限集合是否允许 resource/action。
func PermissionsAllow(permissions []Permission, resource, action string) bool {
	action = strings.ToLower(strings.TrimSpace(action))
	if !strings.EqualFold(action, `read`) && !strings.EqualFold(action, `write`) {
		return false
	}
	for _, item := range permissions {
		if !strings.EqualFold(item.Resource, resource) {
			continue
		}
		return contains(item.Actions, action)
	}
	return false
}

// Authorize 判断指定 Key 是否拥有业务资源/动作权限。
// Key 已删除、停用、总开关关闭或权限未配置时一律拒绝（fail-closed）。
func Authorize(keyID, resource, action string) bool {
	if strings.Compare(strings.TrimSpace(keyID), ``) == 0 || strings.Compare(strings.TrimSpace(resource), ``) == 0 {
		return false
	}
	st := currentSnapshot()
	if !st.Enabled {
		return false
	}
	for _, key := range st.Keys {
		if strings.Compare(key.ID, keyID) != 0 {
			continue
		}
		if !key.Enabled {
			return false
		}
		return PermissionsAllow(key.Permissions, resource, action)
	}
	return false
}

func clonePermissions(in []Permission) []Permission {
	out := make([]Permission, len(in))
	for i, item := range in {
		item.Actions = append([]string(nil), item.Actions...)
		out[i] = item
	}
	return out
}

func scopeOption(resource string) (ScopeOption, bool) {
	for _, item := range scopeOptions {
		if strings.EqualFold(item.Resource, resource) {
			return item, true
		}
	}
	return ScopeOption{}, false
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if strings.Compare(item, target) == 0 {
			return true
		}
	}
	return false
}
