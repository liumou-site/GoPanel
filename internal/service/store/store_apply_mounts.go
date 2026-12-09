// store_apply_mounts.go 安装时用户提交的挂载配置：合并 spec 默认值并校验。
//
// 安装向导第 1 步的「挂载配置」表单行为：
//   - 宿主机路径以 spec [[volumes]] 声明的值为默认值回填，允许用户修改；
//   - 容器内路径只读展示（作为匹配 compose 卷条的键）；
//   - 支持用户新增额外挂载，并可为每行设置属主 / 属组（uid / gid）。
//
// 面板随后负责：mkdir -p 创建缺失的宿主机目录并 chown（见 store_mount.go），
// 以及把用户改写的挂载同步注入编排文件（见 store_volumes_inject.go）。
package service

import (
	"fmt"
	"strings"
)

// StoreApplyMount 用户提交的单个挂载配置（安装向导挂载表单逐行收集）
type StoreApplyMount struct {
	Host      string `json:"host"`      // 宿主机路径（相对应用工作目录或绝对路径）
	Container string `json:"container"` // 容器内路径（spec 默认项只读展示，作为匹配键）
	UID       string `json:"uid"`       // 属主：数字 ID 或英文用户名（空=不调整属主）
	GID       string `json:"gid"`       // 属组：数字 ID 或英文组名（空=缺省取 uid）
	ReadOnly  *bool  `json:"read_only"` // 是否只读挂载：nil = 沿用 spec 声明（缺省可读写）
}

// effectiveStoreMounts 汇总本次安装实际生效的挂载配置：
// 采用用户在安装向导中提交的配置（含 spec 默认值回填与新增项）；
// 未提交任何挂载（如首次生成安装计划预览）时按 spec 声明取值。
// 逐行校验宿主路径 / 容器路径非空，uid / gid 沿用 validateStoreOwnerKey 规则。
func effectiveStoreMounts(spec *StoreAppSpec, submitted []StoreApplyMount) ([]StoreMount, []string, error) {
	if len(submitted) == 0 {
		return spec.Volumes, nil, nil
	}
	specByContainer := make(map[string]StoreMount, len(spec.Volumes))
	for _, m := range spec.Volumes {
		specByContainer[strings.TrimSpace(m.Container)] = m
	}
	out := make([]StoreMount, 0, len(submitted))
	warnings := make([]string, 0)
	seen := make(map[string]struct{}, len(submitted))
	for _, item := range submitted {
		host := strings.TrimSpace(item.Host)
		container := strings.TrimSpace(item.Container)
		if strings.Compare(host, ``) == 0 || strings.Compare(container, ``) == 0 {
			continue // 未填完的行忽略（不参与创建与注入）
		}
		if _, dup := seen[container]; dup {
			warnings = append(warnings, fmt.Sprintf(`挂载 %s 重复声明，仅保留第一条`, container))
			continue
		}
		seen[container] = struct{}{}
		uid, gid := strings.TrimSpace(item.UID), strings.TrimSpace(item.GID)
		if err := validateStoreOwnerKey(`卷挂载 `+host+` 的 uid`, uid); err != nil {
			return nil, nil, err
		}
		if err := validateStoreOwnerKey(`卷挂载 `+host+` 的 gid`, gid); err != nil {
			return nil, nil, err
		}
		// spec 默认项若未填属主 / 属组则沿用 spec 声明（前端默认已回填，此处兜底）；
		// 只读标记与配置初始化同理：用户未显式指定时沿用 spec 声明
		readOnly, syncFrom, syncRequired := false, ``, false
		if base, ok := specByContainer[container]; ok {
			readOnly = base.ReadOnly
			syncFrom, syncRequired = base.SyncFrom, base.SyncRequired
			if strings.Compare(uid, ``) == 0 && strings.Compare(gid, ``) == 0 {
				uid, gid = base.UID, base.GID
			}
		}
		if item.ReadOnly != nil {
			readOnly = *item.ReadOnly
		}
		// 同步声明由 spec 承载（安装向导不改同步行为，只改宿主机路径）：
		// 回填 spec 基线，避免「改过宿主路径」导致配置初始化被静默取消
		out = append(out, StoreMount{
			Host: host, Container: container, ReadOnly: readOnly, UID: uid, GID: gid,
			SyncFrom: syncFrom, SyncRequired: syncRequired,
		})
	}
	return out, warnings, nil
}

// storeMountOverrides 用户提交的宿主机路径改写映射（容器路径 → 宿主机路径）：
// 配置初始化要落在用户实际选定的位置，而不是 spec 里的默认值。
func storeMountOverrides(submitted []StoreApplyMount) map[string]string {
	if len(submitted) == 0 {
		return nil
	}
	out := make(map[string]string, len(submitted))
	for _, item := range submitted {
		container, host := strings.TrimSpace(item.Container), strings.TrimSpace(item.Host)
		if strings.Compare(container, ``) == 0 || strings.Compare(host, ``) == 0 {
			continue
		}
		out[container] = host
	}
	return out
}

// storeMountsChanged 判断生效挂载与 spec 声明是否不同：任一宿主机路径 / 只读
// 标记不同、或条目集合（按容器路径比对）不一致都视为已改动。仅用于决定是否
// 需要重写 compose volumes——未改动时保持模板渲染结果原样，避免无谓的 YAML 重排。
func storeMountsChanged(specMounts, effective []StoreMount) bool {
	if len(specMounts) != len(effective) {
		return true
	}
	byContainer := make(map[string]StoreMount, len(effective))
	for _, m := range effective {
		container := strings.TrimSpace(m.Container)
		if strings.Compare(container, ``) != 0 {
			byContainer[container] = m
		}
	}
	for _, m := range specMounts {
		base, ok := byContainer[strings.TrimSpace(m.Container)]
		if !ok || strings.Compare(strings.TrimSpace(base.Host), strings.TrimSpace(m.Host)) != 0 || base.ReadOnly != m.ReadOnly {
			return true
		}
	}
	return false
}

// storeMountsReadOnly 生效挂载中是否存在只读声明：spec 声明了只读时，即使
// 宿主机路径与模板一致（storeMountsChanged 为 false）也要注入编排文件，
// 把对应卷条目改写为只读，保证「声明了什么就挂载成什么」。
func storeMountsReadOnly(mounts []StoreMount) bool {
	for _, m := range mounts {
		if m.ReadOnly {
			return true
		}
	}
	return false
}
