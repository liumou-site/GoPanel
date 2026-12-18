// store_network_merge.go 服务网络声明的映射/合并与摘要辅助。
package service

import (
	"sort"
	"strings"
)

// storeNetworkListToMap 把列表形态的服务网络声明合并成映射形态。
// 短语法字符串条目与旧版误生成的 `{网络: null}` 条目都能无损转成
// `网络: null`；其它非法条目忽略，避免把坏结构继续写进编排。
func storeNetworkListToMap(list []any) map[string]any {
	out := make(map[string]any, len(list))
	for _, item := range list {
		switch v := item.(type) {
		case string:
			if text := strings.TrimSpace(v); strings.Compare(text, ``) != 0 {
				out[text] = nil
			}
		case map[string]any:
			for key, value := range v {
				out[key] = value
			}
		}
	}
	return out
}

// mergeStoreNetworkMap 处理映射形态：命中则补 ipv4_address / aliases，
// 未命中则新增键；只接入网络（无地址无别名）时保证键存在且值为 null。
func mergeStoreNetworkMap(holder map[string]any, name, staticIP string, aliases []string) map[string]any {
	opts, ok := holder[name].(map[string]any)
	if !ok {
		if _, exists := holder[name]; !exists && strings.Compare(staticIP, ``) == 0 && len(aliases) == 0 {
			holder[name] = nil
			return holder
		}
		opts = map[string]any{}
	}
	if strings.Compare(staticIP, ``) != 0 {
		opts[`ipv4_address`] = staticIP
	}
	if len(aliases) > 0 {
		opts[`aliases`] = mergeStoreNetworkAliasList(opts[`aliases`], aliases)
	}
	if len(opts) == 0 {
		holder[name] = nil
	} else {
		holder[name] = opts
	}
	return holder
}

// mergeStoreNetworkAliasList 保留编排里已有别名并追加声明别名（去重）。
func mergeStoreNetworkAliasList(existing any, aliases []string) []any {
	out := make([]any, 0, len(aliases)+2)
	seen := map[string]struct{}{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if strings.Compare(v, ``) == 0 {
			return
		}
		if _, dup := seen[v]; dup {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	if list, ok := existing.([]any); ok {
		for _, item := range list {
			if text, ok := item.(string); ok {
				add(text)
			}
		}
	}
	for _, alias := range aliases {
		add(alias)
	}
	return out
}

// buildStoreNetworkEntry 生成长语法条目 { <网络>: { ipv4_address, aliases } }。
func buildStoreNetworkEntry(name, staticIP string, aliases []string) any {
	if strings.Compare(staticIP, ``) == 0 && len(aliases) == 0 {
		return map[string]any{name: nil}
	}
	opts := map[string]any{}
	if strings.Compare(staticIP, ``) != 0 {
		opts[`ipv4_address`] = staticIP
	}
	if len(aliases) > 0 {
		opts[`aliases`] = mergeStoreNetworkAliasList(nil, aliases)
	}
	return map[string]any{name: opts}
}

// storeNetworkServiceNames 汇总声明中需要接入网络的服务名（去重排序，
// 供安装计划提示与测试断言使用）。
func storeNetworkServiceNames(nets []StoreNetwork) []string {
	seen := make(map[string]struct{}, len(nets))
	for _, n := range nets {
		if strings.Compare(n.Service, ``) != 0 {
			seen[n.Service] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// storeNetworkSummary 生成网络声明的可读摘要（安装计划告警里用）。
func storeNetworkSummary(nets []StoreNetwork) string {
	parts := make([]string, 0, len(nets))
	for _, n := range nets {
		text := n.Name
		if strings.Compare(n.Subnet, ``) != 0 {
			text += `(` + n.Subnet + `)`
		}
		if n.AttachAll {
			text += ` → 全部服务`
		}
		if strings.Compare(n.Service, ``) != 0 && strings.Compare(n.StaticIP, ``) != 0 {
			text += ` → ` + n.Service + `=` + n.StaticIP
		} else if strings.Compare(n.Service, ``) != 0 && len(n.Aliases) > 0 {
			text += ` → ` + n.Service + `(alias:` + strings.Join(n.Aliases, `,`) + `)`
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, `, `)
}

// applyNetworkDecls 自定义网络声明注入：渲染后写编排顶层 networks 段，并把
// 声明的固定 IP 落到指定服务的 networks 段；模板已声明的同名网络跳过。
// 手工编辑过的编排不再注入（用户内容优先）；YAML 解析失败时降级为告警，
// 安装仍继续（网络交由用户自行在编排里声明）。
func applyNetworkDecls(in composeInject, warnings []string) (string, []string) {
	if in.edited || len(in.spec.Networks) == 0 {
		return in.compose, warnings
	}
	nets := renderStoreNetworks(in.spec.Networks, in.vars)
	injected, netWarnings, err := injectStoreNetworks(in.compose, nets)
	warnings = append(warnings, netWarnings...)
	if err != nil {
		return in.compose, append(warnings, `自定义网络声明注入编排文件失败（`+err.Error()+
			`），请在编排文件中手工声明 networks`)
	}
	warnings = append(warnings, `已按应用描述声明自定义网络：`+storeNetworkSummary(nets))
	return injected, warnings
}
