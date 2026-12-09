// store_permissions.go 特殊权限声明（[permissions]）的规范化与判定。
//
// ipam-go 等应用需要 host 网络 / 容器能力 / 读取宿主机系统指纹文件：应用必须
// 在描述中显式声明用途（实际能力仍由 compose 模板自行编写），面板据此在安装
// 向导展示风险提示并要求用户确认（未确认拒绝安装），并在防火墙逻辑中联动
// （host 网络端口、cap_add、系统文件挂载等）。
package service

import (
	"sort"
	"strings"
)

// StorePermissions 应用声明的特殊权限，安装时前端展示风险提示并要求用户确认。
type StorePermissions struct {
	HostNetwork bool     `json:"host_network"` // 使用 host 网络模式（端口直接监听宿主机，无端口映射语义）
	Privileged  bool     `json:"privileged"`   // 特权容器（privileged: true）
	CapAdd      []string `json:"cap_add"`      // 附加内核能力（NET_RAW / NET_ADMIN 等）
	SystemFiles []string `json:"system_files"` // 只读挂载的宿主机系统文件（如 /etc/machine-id、/sys/class/dmi/id/product_uuid）
	Description string   `json:"description"`  // 权限用途说明（展示给用户）
}

// normalizeStorePermissions 规范化特殊权限声明：剔除空能力/系统文件、去重排序。
// 列表字段始终初始化为空切片（JSON 为 [] 而非 null）。
func normalizeStorePermissions(raw *permissionRaw) StorePermissions {
	perm := StorePermissions{CapAdd: []string{}, SystemFiles: []string{}}
	if raw == nil {
		return perm
	}
	perm.HostNetwork = raw.HostNetwork
	perm.Privileged = raw.Privileged
	perm.Description = strings.TrimSpace(raw.Description)
	perm.CapAdd = storeCleanStringList(raw.CapAdd)
	perm.SystemFiles = storeCleanStringList(raw.SystemFiles)
	return perm
}

// storeCleanStringList 去空、去重并排序的字符串列表（空时返回空切片而非 nil，
// JSON 序列化为 [] 而非 null，前端可直接读取 .length）
func storeCleanStringList(items []string) []string {
	set := map[string]bool{}
	out := []string{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if strings.Compare(item, ``) == 0 || set[item] {
			continue
		}
		set[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

// Visible 是否存在需要用户确认的特殊权限声明
func (p StorePermissions) Visible() bool {
	return p.HostNetwork || p.Privileged || len(p.CapAdd) > 0 || len(p.SystemFiles) > 0
}

// Ptr JSON 下行用：存在需确认的权限时返回指针，否则返回 nil（配合 omitempty
// 整体省略 permissions 字段；值类型会恒输出空对象，前端会误判为已声明特殊权限）
func (p StorePermissions) Ptr() *StorePermissions {
	if !p.Visible() {
		return nil
	}
	return &p
}
