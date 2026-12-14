package servicemgr

// status_select.go 单服务状态查询的两种口径。
//
// 服务管理页（Status）与 webserver / proxy 共用容器感知口径（StatusWithSelection）；
// NativeStatus 保留「只看宿主机原生安装」的专用入口，供站点落盘目标枚举使用。

import (
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// StatusWithSelection 容器感知口径查询单个服务状态（不在清单内返回 nil）。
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

// ContainerStatuses 批量查询清单内服务的容器形态状态（未命中容器不出现在结果中）。
//
// 面向「只要判定是否以容器运行」的调用方（如网站管理页的服务检测）：
// 只列一次容器，不走配置/站点解析（那些要逐个读挂载与 Docker API，成本高）。
// 已停止的容器同样计入（Installed=true / Running=false），与 statusOf 的
// 容器口径一致：服务装在哪、跑没跑，是两个独立事实。
func (s *Service) ContainerStatuses(names []string) map[string]*servicemgrdata.Status {
	out := make(map[string]*servicemgrdata.Status, len(names))
	if len(names) == 0 {
		return out
	}
	items := s.listAllContainers()
	if len(items) == 0 {
		return out
	}
	for _, name := range names {
		entry := findEntry(name)
		if entry == nil {
			continue
		}
		cands := matchContainers(items, entry.ImageHints)
		selected := selectContainer(cands, ``)
		if selected == nil {
			continue
		}
		out[name] = &servicemgrdata.Status{
			Name:        entry.Name,
			DisplayName: entry.DisplayName,
			Description: entry.Description,
			Installed:   true,
			Running:     strings.Compare(string(selected.State), `running`) == 0,
			ActiveState: string(selected.State),
			Unit:        containerNameOf(selected),
			RunMode:     servicemgrdata.ModeDocker,
			Container:   containerInfoOf(selected),
			Containers:  candidateList(cands),
		}
	}
	return out
}

// AllContainerStatuses 列出某服务全部容器实例的状态（默认选中实例排首位）。
// 面向多实例枚举（webserver.Targets 逐实例暴露落盘目标）：只列一次容器，
// 逐候选走 statusOf 完整探测（配置/挂载）；网关实例数通常很少，成本可接受。
func (s *Service) AllContainerStatuses(name string) []*servicemgrdata.Status {
	entry := findEntry(name)
	if entry == nil {
		return nil
	}
	items := s.listAllContainers()
	cands := orderedCandidates(matchContainers(items, entry.ImageHints))
	out := make([]*servicemgrdata.Status, 0, len(cands))
	for _, c := range cands {
		out = append(out, s.statusOf(entry, items, c.ID))
	}
	return out
}
