// store_network_inject.go 自定义网络声明注入编排文件。
//
// 两件事：
//  1. 顶层 networks: 声明——按网络名分组，同名条目合并为一份声明（driver /
//     ipam 配置取首个条目，后续同名条目省略的字段自动继承）；external=true
//     只写 external 与 name；模板已声明同名网络时跳过并告警（模板优先）。
//  2. 服务接入——attach_all / official 网络接入全部服务（跳过 network_mode
//     服务并告警）；声明了 service 的条目只接入该服务，可携带 static_ip 与
//     aliases，短语法网络列表整体升级为长语法映射（compose 不允许混用）。
//
// YAML 解析失败时返回错误，由调用方降级为告警（安装仍继续，只是网络声明未注入）。
package service

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// storeNetworkDeclGroup 同名网络声明合并后的分组。
type storeNetworkDeclGroup struct {
	Name        string
	Config      StoreNetwork
	AttachAll   bool
	Official    bool
	External    bool
	Attachments []StoreNetwork
}

// groupStoreNetworkDecls 按网络名合并声明：网络级配置取首个条目，attach_all /
// official / external 做或合并，服务挂载按条目保留（供逐服务写固定 IP / 别名）。
func groupStoreNetworkDecls(nets []StoreNetwork) []storeNetworkDeclGroup {
	groups := make(map[string]int, len(nets))
	out := make([]storeNetworkDeclGroup, 0, len(nets))
	for _, n := range nets {
		idx, ok := groups[n.Name]
		if !ok {
			idx = len(out)
			groups[n.Name] = idx
			out = append(out, storeNetworkDeclGroup{
				Name: n.Name, Config: n, AttachAll: n.AttachAll,
				Official: n.Official, External: n.External,
			})
		} else {
			g := &out[idx]
			g.AttachAll = g.AttachAll || n.AttachAll
			g.Official = g.Official || n.Official
			g.External = g.External || n.External
			if g.Config.Subnet == `` && n.Subnet != `` {
				g.Config.Subnet = n.Subnet
			}
			if g.Config.Gateway == `` && n.Gateway != `` {
				g.Config.Gateway = n.Gateway
			}
			if g.Config.Driver == `` && n.Driver != `` {
				g.Config.Driver = n.Driver
			}
		}
		if strings.Compare(strings.TrimSpace(n.Service), ``) != 0 {
			out[idx].Attachments = append(out[idx].Attachments, n)
		}
	}
	return out
}

// injectStoreNetworks 把网络声明注入编排文件：返回注入后的内容与告警。
// 声明为空时原样返回；编排为空时返回错误，由调用方降级为告警。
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
	declared := make(map[string]any)
	if existing, ok := doc[`networks`].(map[string]any); ok {
		declared = existing
	}
	groups := groupStoreNetworkDecls(nets)
	patched := false
	for _, g := range groups {
		if _, exists := declared[g.Name]; exists {
			if g.External {
				// external 声明不带 ipam 配置：同名时直接合并引用，不产生告警
				continue
			}
			warnings = append(warnings, fmt.Sprintf(
				`网络 %s 已在编排中声明，应用描述的同名声明被忽略（模板优先）`, g.Name))
			continue
		}
		declared[g.Name] = buildStoreNetworkDecl(g.Config)
		patched = true
	}
	if patched {
		doc[`networks`] = declared
	}
	attached := false
	for _, g := range groups {
		if g.AttachAll || g.Official {
			if attachAllStoreNetworkServices(services, g.Name, &warnings) {
				attached = true
			}
		}
		for _, att := range g.Attachments {
			raw, ok := services[att.Service]
			if !ok {
				warnings = append(warnings, fmt.Sprintf(
					`网络 %s 未接入服务 %s：编排中不存在服务 %s`, g.Name, att.Service, att.Service))
				continue
			}
			svc, ok := raw.(map[string]any)
			if !ok {
				warnings = append(warnings, fmt.Sprintf(
					`网络 %s 未接入服务 %s：服务结构异常`, g.Name, att.Service))
				continue
			}
			if mode := storeServiceNetworkMode(svc); strings.Compare(mode, ``) != 0 {
				warnings = append(warnings, fmt.Sprintf(
					`网络 %s 未接入服务 %s：该服务使用 network_mode=%s，不能同时声明 networks`,
					g.Name, att.Service, mode))
				continue
			}
			svc[`networks`] = attachStoreNetwork(svc[`networks`], g.Name, att.StaticIP, att.Aliases)
			attached = true
		}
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
func buildStoreNetworkDecl(n StoreNetwork) map[string]any {
	decl := map[string]any{}
	if n.External {
		decl[`external`] = true
		decl[`name`] = n.Name
		return decl
	}
	if strings.Compare(n.Driver, ``) != 0 && strings.Compare(n.Driver, `bridge`) != 0 {
		decl[`driver`] = n.Driver
	}
	if strings.Compare(n.Subnet, ``) == 0 && strings.Compare(n.Gateway, ``) == 0 {
		return decl
	}
	cfg := map[string]any{}
	if strings.Compare(n.Subnet, ``) != 0 {
		cfg[`subnet`] = n.Subnet
	}
	if strings.Compare(n.Gateway, ``) != 0 {
		cfg[`gateway`] = n.Gateway
	}
	decl[`ipam`] = map[string]any{`config`: []any{cfg}}
	return decl
}

// attachAllStoreNetworkServices 把网络接入编排中的所有服务（官方默认网络或
// attach_all 自定义网络）。使用 network_mode 的服务不能声明 networks，跳过并告警。
func attachAllStoreNetworkServices(services map[string]any, name string, warnings *[]string) bool {
	if len(services) == 0 {
		*warnings = append(*warnings, fmt.Sprintf(
			`网络 %s 未接入任何服务：编排中没有 services`, name))
		return false
	}
	names := make([]string, 0, len(services))
	for svcName := range services {
		names = append(names, svcName)
	}
	sort.Strings(names)
	attached := false
	for _, svcName := range names {
		svc, ok := services[svcName].(map[string]any)
		if !ok {
			*warnings = append(*warnings, fmt.Sprintf(
				`网络 %s 未接入服务 %s：服务结构异常`, name, svcName))
			continue
		}
		if mode := storeServiceNetworkMode(svc); strings.Compare(mode, ``) != 0 {
			*warnings = append(*warnings, fmt.Sprintf(
				`网络 %s 未接入服务 %s：该服务使用 network_mode=%s，不能同时声明 networks`,
				name, svcName, mode))
			continue
		}
		svc[`networks`] = attachStoreNetwork(svc[`networks`], name, ``, nil)
		attached = true
	}
	return attached
}

// storeServiceNetworkMode 返回服务显式声明的 network_mode（空 = 未声明）。
func storeServiceNetworkMode(svc map[string]any) string {
	mode, _ := svc[`network_mode`].(string)
	return strings.TrimSpace(mode)
}

// attachStoreNetwork 把网络接入服务的 networks 字段：
//   - 空 → 新建长语法映射；
//   - 短语法字符串列表 → 整表升级为长语法（已有网络保留为 {name: null}）；
//   - 长语法列表/映射 → 命中补 ipv4_address / aliases，未命中追加。
func attachStoreNetwork(entry any, name, staticIP string, aliases []string) any {
	switch v := entry.(type) {
	case nil:
		return buildStoreNetworkEntry(name, staticIP, aliases)
	case string:
		if strings.Compare(strings.TrimSpace(v), ``) == 0 {
			return buildStoreNetworkEntry(name, staticIP, aliases)
		}
		if strings.Compare(strings.TrimSpace(v), name) == 0 {
			return buildStoreNetworkEntry(name, staticIP, aliases)
		}
		return mergeStoreNetworkMap(map[string]any{strings.TrimSpace(v): nil}, name, staticIP, aliases)
	case []any:
		return mergeStoreNetworkMap(storeNetworkListToMap(v), name, staticIP, aliases)
	case map[string]any:
		return mergeStoreNetworkMap(v, name, staticIP, aliases)
	default:
		return buildStoreNetworkEntry(name, staticIP, aliases)
	}
}
