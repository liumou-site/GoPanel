// lxc_resource.go LXC 容器 CPU / 内存规格服务入口。
//
// 只在当前引擎为 LXC 时放开：运行中调整会写宿主机 cgroup，其他引擎不得调用。
package container

import (
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// LXCContainerResource 查询 LXC 容器 CPU / 内存规格与当前使用量。
func (s *Service) LXCContainerResource(name string) (containerdata.LXCResourceInfo, error) {
	if !s.isLXCEngine() {
		return containerdata.LXCResourceInfo{}, errNotLXCEngine
	}
	return lxcapi.InspectContainerResource(strings.TrimSpace(name))
}

// UpdateLXCContainerResource 调整 LXC 容器 CPU / 内存规格。
func (s *Service) UpdateLXCContainerResource(opt containerdata.LXCResourceUpdate) (containerdata.LXCResourceInfo, error) {
	if !s.isLXCEngine() {
		return containerdata.LXCResourceInfo{}, errNotLXCEngine
	}
	return lxcapi.UpdateContainerResource(opt)
}

func (s *Service) isLXCEngine() bool {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return false
	}
	return strings.EqualFold(target.Kind, settingsdata.KindLXC)
}
