// permission.go CLI 业务权限参数解析（--permission resource:action，可重复）。
package apikeycli

import (
	"fmt"
	"strings"

	apikeysvc "cnb.cool/liumou178/GoPanel/internal/service/apikey"
)

// parsePermissions 把 `resource:read` / `resource:write` 规格合并为权限集合。
func parsePermissions(specs []string) ([]apikeysvc.Permission, error) {
	if len(specs) == 0 {
		return nil, fmt.Errorf(`必须用 --permission 指定至少一项业务权限，例如 --permission dashboard:read`)
	}
	byResource := map[string][]string{}
	for _, spec := range specs {
		spec = strings.TrimSpace(spec)
		parts := strings.SplitN(spec, `:`, 2)
		if len(parts) != 2 || strings.Compare(strings.TrimSpace(parts[0]), ``) == 0 || strings.Compare(strings.TrimSpace(parts[1]), ``) == 0 {
			return nil, fmt.Errorf(`权限格式应为 resource:action: %s`, spec)
		}
		resource := strings.TrimSpace(parts[0])
		action := strings.ToLower(strings.TrimSpace(parts[1]))
		byResource[resource] = append(byResource[resource], action)
	}
	list := make([]apikeysvc.Permission, 0, len(byResource))
	for resource, actions := range byResource {
		list = append(list, apikeysvc.Permission{Resource: resource, Actions: actions})
	}
	return apikeysvc.ValidatePermissions(list)
}

// formatPermissions 把权限集合压成 `resource:read,write` 的可读文本。
func formatPermissions(permissions []apikeysvc.Permission) string {
	if len(permissions) == 0 {
		return `未配置（拒绝调用）`
	}
	parts := make([]string, 0, len(permissions))
	for _, item := range permissions {
		parts = append(parts, item.Resource+`:`+strings.Join(item.Actions, `,`))
	}
	return strings.Join(parts, `; `)
}
