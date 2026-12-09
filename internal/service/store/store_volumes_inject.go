// store_volumes_inject.go 挂载配置注入编排文件。
//
// 安装向导第 1 步允许用户修改宿主机路径、新增额外挂载；为保证「改了什么就
// 挂载什么」，这里按用户提交的挂载配置同步更新 compose 的 volumes：
//   - 已在服务中出现的容器路径（短语法 "host:container" 或长语法 target）→ 改写 host；
//   - 未在任何服务 volumes 中出现的容器路径（用户新增挂载）→ 追加到第一个服务。
//
// YAML 解析失败时返回错误：调用方降级为仅落盘不打补丁，并给出告警。
package service

import (
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// injectStoreVolumes 把挂载配置注入编排文件各服务的 volumes。
// 幂等：已存在的容器路径被改写，新增路径追加一次；同一容器路径只出现一次。
// 挂载声明的只读标记一并生效：匹配条目补写 ro / read_only（已有的只读后缀保留），
// 新增条目按声明生成。
func injectStoreVolumes(composeText string, mounts []StoreMount) (string, error) {
	byContainer := make(map[string]StoreMount, len(mounts)) // 容器路径 → 挂载声明
	for _, m := range mounts {
		container := strings.TrimSpace(m.Container)
		host := strings.TrimSpace(m.Host)
		if strings.Compare(container, ``) != 0 && strings.Compare(host, ``) != 0 {
			byContainer[container] = m
		}
	}
	if len(byContainer) == 0 {
		return composeText, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return ``, err
	}
	services, ok := doc[`services`].(map[string]any)
	if !ok || len(services) == 0 {
		return composeText, nil
	}
	// 第一遍：改写已有服务中匹配容器路径的卷条目
	for _, raw := range services {
		rewriteServiceVolumes(raw, byContainer)
	}
	// 收集全部服务已挂载的容器路径（去重）
	existing := collectMountedTargets(services)
	// 第二遍：用户新增挂载（容器路径尚未出现）追加到第一个服务的 volumes
	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	first, ok := services[names[0]].(map[string]any)
	if !ok {
		return composeText, nil
	}
	appendMissingVolumes(first, mounts, existing)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ``, err
	}
	return string(out), nil
}

// storeShortVolume 解析短语法卷条目的宿主路径 / 容器路径 / 选项后缀
// （如 "./data:/var/lib/mysql:ro" → "./data"、"/var/lib/mysql"、"ro"）。
// 容器路径按第一个冒号后的首段取（Linux 容器路径不含冒号），支持 :ro / :rw / :z 等后缀。
func storeShortVolume(entry string) (container, flags string, ok bool) {
	idx := strings.Index(entry, `:`)
	if idx < 0 {
		return ``, ``, false
	}
	host := strings.TrimSpace(entry[:idx])
	if strings.Compare(host, ``) == 0 {
		return ``, ``, false
	}
	rest := entry[idx+1:]
	container, flagPart, hasFlags := strings.Cut(rest, `:`)
	container = strings.TrimSpace(container)
	if strings.Compare(container, ``) == 0 {
		return ``, ``, false
	}
	if hasFlags {
		flags = strings.TrimSpace(flagPart)
	}
	return container, flags, true
}

// storeVolumeFlags 在卷条目选项后缀上落实只读声明：声明只读且后缀尚未包含 ro
// 时追加（空后缀补成 ro）；未声明只读时原样保留——模板自带 ro 表示作者显式
// 声明只读，注入不做剥离。
func storeVolumeFlags(flags string, readOnly bool) string {
	if !readOnly {
		return flags
	}
	for _, f := range strings.Split(flags, `,`) {
		if strings.Compare(strings.TrimSpace(f), `ro`) == 0 {
			return flags
		}
	}
	if strings.Compare(flags, ``) == 0 {
		return `ro`
	}
	return flags + `,ro`
}

// storeVolumeEntry 生成挂载条目：宿主机路径含冒号时用长语法（短语法会产生歧义），
// 否则用 "host:container[:flags]" 短语法；选项后缀（如 ro）一并保留。
func storeVolumeEntry(host, container, flags string) any {
	if strings.Contains(host, `:`) {
		entry := map[string]any{`type`: `bind`, `source`: host, `target`: container}
		for _, f := range strings.Split(flags, `,`) {
			if strings.Compare(strings.TrimSpace(f), `ro`) == 0 {
				entry[`read_only`] = true
				break
			}
		}
		return entry
	}
	if strings.Compare(flags, ``) != 0 {
		return host + `:` + container + `:` + flags
	}
	return host + `:` + container
}

// rewriteServiceVolumes 改写单个服务中匹配容器路径的卷条目（短语法改 host，
// 长语法改 source / read_only）。
func rewriteServiceVolumes(raw any, byContainer map[string]StoreMount) {
	svc, ok := raw.(map[string]any)
	if !ok {
		return
	}
	vols, ok := svc[`volumes`].([]any)
	if !ok {
		return
	}
	for i, entry := range vols {
		switch vol := entry.(type) {
		case string:
			if container, flags, found := storeShortVolume(vol); found {
				if base, hit := byContainer[container]; hit {
					vols[i] = storeVolumeEntry(base.Host, container, storeVolumeFlags(flags, base.ReadOnly))
				}
			}
		case map[string]any:
			container, _ := vol[`target`].(string)
			if base, hit := byContainer[strings.TrimSpace(container)]; hit {
				vol[`type`] = `bind`
				vol[`source`] = base.Host
				if base.ReadOnly {
					vol[`read_only`] = true
				}
			}
		}
	}
}

// collectMountedTargets 收集全部服务已挂载的容器路径（去重）。
func collectMountedTargets(services map[string]any) map[string]struct{} {
	existing := make(map[string]struct{})
	for _, raw := range services {
		svc, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		vols, _ := svc[`volumes`].([]any)
		for _, entry := range vols {
			switch vol := entry.(type) {
			case string:
				if container, _, found := storeShortVolume(vol); found {
					existing[container] = struct{}{}
				}
			case map[string]any:
				if container, ok := vol[`target`].(string); ok {
					existing[strings.TrimSpace(container)] = struct{}{}
				}
			}
		}
	}
	return existing
}

// appendMissingVolumes 把用户新增挂载（容器路径尚未出现）追加到第一个服务的 volumes。
func appendMissingVolumes(first map[string]any, mounts []StoreMount, existing map[string]struct{}) {
	vols, _ := first[`volumes`].([]any)
	added := false
	for _, m := range mounts {
		container, host := strings.TrimSpace(m.Container), strings.TrimSpace(m.Host)
		if strings.Compare(container, ``) == 0 || strings.Compare(host, ``) == 0 {
			continue
		}
		if _, exists := existing[container]; exists {
			continue
		}
		vols = append(vols, storeVolumeEntry(host, container, storeVolumeFlags(``, m.ReadOnly)))
		existing[container] = struct{}{}
		added = true
	}
	if added {
		first[`volumes`] = vols
	}
}
