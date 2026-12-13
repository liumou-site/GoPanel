// lxc_startup.go LXC 容器开机自启与启动顺序服务入口。
//
// 只在当前引擎为 LXC 时放开：启动策略会写入宿主机容器 config，由
// lxc-autostart 在宿主机启动时读取，其他引擎没有等价语义。
package container

import (
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// LXCContainerStartup 查询 LXC 容器开机自启与启动顺序。
func (s *Service) LXCContainerStartup(name string) (containermodel.LXCStartupInfo, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCStartupInfo{}, err
	}
	return lxcapi.InspectContainerStartup(strings.TrimSpace(name))
}

// UpdateLXCContainerStartup 调整 LXC 容器开机自启与启动顺序。
func (s *Service) UpdateLXCContainerStartup(opt containermodel.LXCStartupUpdate) (containermodel.LXCStartupInfo, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCStartupInfo{}, err
	}
	return lxcapi.UpdateContainerStartup(opt)
}
