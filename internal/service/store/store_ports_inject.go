// store_ports_inject.go 安装向导删除端口映射后的编排裁剪。
//
// 端口行来自 app.toml [[ports]]，用户在 Docker 安装向导中可逐行删除。
// req.Ports 为空数组表示全部删除；非空数组表示保留的端口行（含容器内端口）。
// 这里只删除「应用声明过、但用户已删除」的映射，不碰 compose 中应用未声明的
// 边车端口（如数据库 sidecar），避免误删。旧版请求不带容器端口（container 为空）
// 时不做裁剪，保持兼容。
package service

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// storePortEntry 编排端口条目中用于匹配的容器端口与协议。
type storePortEntry struct {
	container string
	protocol  string
}

// applyStorePortInjection 安装计划中的端口裁剪入口：手工编辑编排或升级时
// 保持原编排；其余情况按剩余端口裁剪，并把失败 / 删除说明追加到安装告警。
func applyStorePortInjection(
	compose string, spec *StoreAppSpec, req *StoreApplyRequest, warnings []string,
) (string, []string) {
	if spec == nil || req == nil || req.Upgrade || strings.Compare(strings.TrimSpace(req.ComposeOverride), ``) != 0 || req.Ports == nil {
		return compose, warnings
	}
	out, removed, err := injectStorePorts(compose, spec.Ports, req.Ports)
	if err != nil {
		return compose, append(warnings, `端口映射裁剪失败（`+err.Error()+`），请检查编排文件语法`)
	}
	if len(removed) == 0 {
		return out, warnings
	}
	return out, append(warnings, `已按安装向导删除 `+fmt.Sprint(len(removed))+` 个端口映射：`+
		strings.Join(removed, `、`)+`（不会发布这些端口，也不放行防火墙）`)
}

// injectStorePorts 按安装向导提交的端口集合裁剪 compose 的 ports 条目。
// 返回被删除的端口描述；没有任何条目被删除时原样返回 compose。
func injectStorePorts(composeText string, declared []StorePort, submitted []StoreApplyPort) (string, []string, error) {
	if len(declared) == 0 || submitted == nil || !storeSubmittedPortsUsable(submitted) {
		return composeText, nil, nil
	}
	declaredByKey := make(map[string]StorePort, len(declared))
	for _, item := range declared {
		declaredByKey[storePortMatchKey(item.Container, item.Protocol)] = item
	}
	keepByKey := make(map[string]struct{}, len(submitted))
	for _, item := range submitted {
		keepByKey[storePortMatchKey(item.Container, item.Protocol)] = struct{}{}
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return ``, nil, err
	}
	services, ok := doc[`services`].(map[string]any)
	if !ok || len(services) == 0 {
		return composeText, nil, nil
	}
	removedKeys := make(map[string]struct{})
	for _, raw := range services {
		svc, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ports, ok := svc[`ports`].([]any)
		if !ok {
			continue
		}
		kept := make([]any, 0, len(ports))
		for _, entry := range ports {
			item, ok := parseStoreComposePort(entry)
			if !ok {
				kept = append(kept, entry)
				continue
			}
			key := storePortMatchKey(item.container, item.protocol)
			if _, declaredHit := declaredByKey[key]; !declaredHit {
				kept = append(kept, entry) // 应用未声明的边车端口保持原样
				continue
			}
			if _, keep := keepByKey[key]; keep {
				kept = append(kept, entry)
				continue
			}
			removedKeys[key] = struct{}{}
		}
		if len(kept) == 0 {
			delete(svc, `ports`)
		} else if len(kept) != len(ports) {
			svc[`ports`] = kept
		}
	}
	if len(removedKeys) == 0 {
		return composeText, nil, nil
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ``, nil, err
	}
	// 按声明顺序输出提示，保证同一组端口行的告警稳定可读。
	removed := make([]string, 0, len(removedKeys))
	for _, item := range declared {
		if _, hit := removedKeys[storePortMatchKey(item.Container, item.Protocol)]; !hit {
			continue
		}
		host := strings.TrimSpace(item.Host)
		if strings.Compare(host, ``) == 0 {
			host = `随机宿主机端口`
		}
		removed = append(removed, fmt.Sprintf(`%s→%s/%s`, host, item.Container, normalizeStorePortProtocol(item.Protocol)))
	}
	return string(out), removed, nil
}

// storeSubmittedPortsUsable 判断提交端口是否具备裁剪条件：旧版请求只带宿主机
// 端口、没有容器端口，无法安全识别要删除的行，保持编排不动；空数组则代表
// 用户已删除全部端口。
func storeSubmittedPortsUsable(ports []StoreApplyPort) bool {
	if len(ports) == 0 {
		return true
	}
	for _, item := range ports {
		if strings.Compare(strings.TrimSpace(item.Container), ``) == 0 {
			return false
		}
	}
	return true
}

// storePortMatchKey 端口匹配键：容器内端口 + 协议（协议空值按 tcp）。
func storePortMatchKey(container, protocol string) string {
	return strings.TrimSpace(container) + `/` + normalizeStorePortProtocol(protocol)
}

// normalizeStorePortProtocol 协议归一：仅 udp 为 UDP，其余按 tcp。
func normalizeStorePortProtocol(protocol string) string {
	if strings.EqualFold(strings.TrimSpace(protocol), `udp`) {
		return `udp`
	}
	return `tcp`
}

// parseStoreComposePort 兼容 compose 端口短语法（[host:]container[/proto]）
// 与长语法（target / published / protocol）。
func parseStoreComposePort(entry any) (storePortEntry, bool) {
	switch value := entry.(type) {
	case string:
		return parseStoreComposePortString(value)
	case map[string]any:
		target, ok := value[`target`]
		if !ok {
			return storePortEntry{}, false
		}
		container := strings.TrimSpace(fmt.Sprint(target))
		if strings.Compare(container, ``) == 0 {
			return storePortEntry{}, false
		}
		protocol := `tcp`
		if raw, ok := value[`protocol`].(string); ok {
			protocol = normalizeStorePortProtocol(raw)
		}
		return storePortEntry{container: container, protocol: protocol}, true
	default:
		return storePortEntry{}, false
	}
}

// parseStoreComposePortString 解析短语法端口条目，容器端口取最后一个冒号后的
// 段（兼容 127.0.0.1:8080:80 与 [::1]:8080:80），协议后缀仅识别 tcp / udp。
func parseStoreComposePortString(raw string) (storePortEntry, bool) {
	text := strings.TrimSpace(raw)
	if strings.Compare(text, ``) == 0 {
		return storePortEntry{}, false
	}
	protocol := `tcp`
	if index := strings.LastIndex(text, `/`); index >= 0 {
		suffix := strings.ToLower(strings.TrimSpace(text[index+1:]))
		if strings.EqualFold(suffix, `tcp`) || strings.EqualFold(suffix, `udp`) {
			protocol = suffix
			text = strings.TrimSpace(text[:index])
		}
	}
	container := text
	if index := strings.LastIndex(text, `:`); index >= 0 {
		container = strings.TrimSpace(text[index+1:])
	}
	if strings.Compare(container, ``) == 0 {
		return storePortEntry{}, false
	}
	return storePortEntry{container: container, protocol: protocol}, true
}
