// store_network_inject.go 自定义网络声明注入编排文件。
//
// 两件事：
//  1. 顶层 networks: 声明——按 [[networks]] 逐条写入 name / driver / ipam 配置；
//     external=true 的网络只写 external 与 name（网络须已存在，面板不创建）；
//     模板已声明同名网络时跳过并告警（模板优先，注入不覆盖作者手写的完整配置）。
//  2. 服务接入——声明了 static_ip 的服务在 services.<服务>.networks 上补该网络，
//     并用长语法 [ { <网络>: { ipv4_address: <地址> } } ] 承载固定 IP；
//     服务原本用短语法列出网络时，整个列表升级为长语法（混用不被 compose 接受）。
//
// YAML 解析失败时返回错误，由调用方降级为告警（安装仍继续，只是网络声明未注入）。
package service

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// injectStoreNetworks 把网络声明注入编排文件：返回注入后的内容与告警。
// 声明为空时原样返回；编排为空（binary 应用没有 compose / docker 应用缺模板）
// 时返回错误，由调用方降级为告警——空文本解析后 doc 为 nil，直接写入会 panic。
func injectStoreNetworks(composeText string, nets []StoreNetwork) (string, []string, error) {
	if len(nets) == 0 {
		return composeText, nil, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return ``, nil, err
	}
	if doc == nil {
		return ``, nil, fmt.Errorf(`编排文件为空，无处注入网络声明`)
	}
	services, _ := doc[`services`].(map[string]any)
	warnings := make([]string, 0)
	// 顶层 networks：合并进已有声明，同名条目交给模板并告警
	declared := make(map[string]any)
	if existing, ok := doc[`networks`].(map[string]any); ok {
		declared = existing
	}
	patched := false
	for _, n := range nets {
		if _, exists := declared[n.Name]; exists {
			warnings = append(warnings, fmt.Sprintf(
				`网络 %s 已在编排中声明，应用描述的同名声明被忽略（模板优先）`, n.Name))
			continue
		}
		declared[n.Name] = buildStoreNetworkDecl(n)
		patched = true
	}
	if patched {
		doc[`networks`] = declared
	}
	// 服务接入：先把每个声明了固定 IP 的服务接上网络，再补 ipv4_address
	attached := false
	for _, n := range nets {
		if n.Service == `` {
			continue
		}
		raw, ok := services[n.Service]
		if !ok {
			warnings = append(warnings, fmt.Sprintf(
				`网络 %s 的固定 IP 未注入：编排中不存在服务 %s`, n.Name, n.Service))
			continue
		}
		svc, ok := raw.(map[string]any)
		if !ok {
			warnings = append(warnings, fmt.Sprintf(
				`网络 %s 的固定 IP 未注入：服务 %s 结构异常`, n.Name, n.Service))
			continue
		}
		entry := svc[`networks`]
		if n.StaticIP == `` {
			// 只接入网络，不指定地址
			svc[`networks`] = attachStoreNetwork(entry, n.Name, ``)
			attached = true
			continue
		}
		svc[`networks`] = attachStoreNetwork(entry, n.Name, n.StaticIP)
		attached = true
	}
	if !patched && !attached {
		return composeText, warnings, nil
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ``, warnings, err
	}
	return string(out), warnings, nil
}

// buildStoreNetworkDecl 生成单个网络的顶层声明。
// external=true：只声明 external 与 name（网络须已存在）；否则写入 driver，
// 有子网 / 网关时补 ipam.config。
func buildStoreNetworkDecl(n StoreNetwork) map[string]any {
	decl := map[string]any{}
	if n.External {
		decl[`external`] = true
		decl[`name`] = n.Name
		return decl
	}
	if n.Driver != `` && n.Driver != `bridge` {
		decl[`driver`] = n.Driver
	}
	if n.Subnet == `` && n.Gateway == `` {
		return decl
	}
	cfg := map[string]any{}
	if n.Subnet != `` {
		cfg[`subnet`] = n.Subnet
	}
	if n.Gateway != `` {
		cfg[`gateway`] = n.Gateway
	}
	decl[`ipam`] = map[string]any{`config`: []any{cfg}}
	return decl
}

// attachStoreNetwork 把网络接入服务的 networks 字段：
//   - 空 → 新建长语法列表；
//   - 短语法字符串列表 → **整表升级为长语法**（compose 不允许同一服务混用
//     短语法字符串与长语法映射），已有网络原样保留为 {name: nil}；
//   - 长语法列表 → 命中则补 ipv4_address，未命中则追加一条；
//   - 键值映射形态（长语法简写）→ 直接补 ipv4_address。
//
// staticIP 为空表示只接入网络，不写地址。
func attachStoreNetwork(entry any, name, staticIP string) any {
	switch v := entry.(type) {
	case nil:
		return []any{buildStoreNetworkEntry(name, staticIP)}
	case []any:
		return mergeStoreNetworkList(normalizeStoreNetworkList(v), name, staticIP)
	case map[string]any:
		return mergeStoreNetworkMap(v, name, staticIP)
	default:
		return []any{buildStoreNetworkEntry(name, staticIP)}
	}
}

// normalizeStoreNetworkList 把短语法字符串条目升级为长语法映射形态
// （`- app-net` → `- app-net: null`），保证整表是同一种写法。
func normalizeStoreNetworkList(list []any) []any {
	out := make([]any, 0, len(list))
	for _, item := range list {
		if text, ok := item.(string); ok {
			text = strings.TrimSpace(text)
			if text == `` {
				continue
			}
			out = append(out, map[string]any{text: nil})
			continue
		}
		out = append(out, item)
	}
	return out
}

// mergeStoreNetworkList 处理长语法列表：命中则补地址，未命中则追加一条。
func mergeStoreNetworkList(list []any, name, staticIP string) []any {
	for _, item := range list {
		holder, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if _, hit := holder[name]; hit {
			mergeStoreNetworkMap(holder, name, staticIP)
			return list
		}
	}
	return append(list, buildStoreNetworkEntry(name, staticIP))
}

// mergeStoreNetworkMap 处理映射形态：命中则补 ipv4_address，未命中则新增键。
func mergeStoreNetworkMap(holder map[string]any, name, staticIP string) map[string]any {
	if staticIP == `` {
		if _, exists := holder[name]; !exists {
			holder[name] = nil
		}
		return holder
	}
	if opts, ok := holder[name].(map[string]any); ok {
		opts[`ipv4_address`] = staticIP
		return holder
	}
	holder[name] = map[string]any{`ipv4_address`: staticIP}
	return holder
}

// buildStoreNetworkEntry 生成长语法条目 { <网络>: { ipv4_address: <地址> } }。
func buildStoreNetworkEntry(name, staticIP string) any {
	if staticIP == `` {
		return map[string]any{name: nil}
	}
	return map[string]any{name: map[string]any{`ipv4_address`: staticIP}}
}

// storeNetworkServiceNames 汇总声明中需要接入网络的服务名（去重排序，
// 供安装计划提示与测试断言使用）。
func storeNetworkServiceNames(nets []StoreNetwork) []string {
	seen := make(map[string]struct{}, len(nets))
	for _, n := range nets {
		if n.Service != `` {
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
		if n.Subnet != `` {
			text += `(` + n.Subnet + `)`
		}
		if n.Service != `` && n.StaticIP != `` {
			text += ` → ` + n.Service + `=` + n.StaticIP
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
