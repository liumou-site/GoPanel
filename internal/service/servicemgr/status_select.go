package servicemgr

// status_select.go 单服务状态查询（多容器实例按 ID 选中目标容器）。

import servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"

// StatusWithSelection 查询单个服务状态（不在清单内返回 nil）。
// containerID 指定多实例场景下手动选中的目标容器；
// 空 ID 或未命中回退默认选择：host 网络运行中 > host 网络 > 运行中 > 首个候选。
func (s *Service) StatusWithSelection(name, containerID string) *servicemgrdata.Status {
	entry := findEntry(name)
	if entry == nil {
		return nil
	}
	return s.statusOf(entry, s.listAllContainers(), containerID)
}

// NativeStatus 仅探测原生（宿主机 systemd / 裸二进制）安装形态，
// 忽略容器运行实例（站点配置落盘需要同时暴露「宿主机 nginx」与
// 「容器 openresty」两类目标，StatusWithSelection 只能二选一）。
// 不在清单内返回 nil。
func (s *Service) NativeStatus(name string) *servicemgrdata.Status {
	entry := findEntry(name)
	if entry == nil {
		return nil
	}
	return s.statusOf(entry, nil, ``)
}
