// lxc_archive.go LXC 克隆服务入口（模板 / 克隆 / 导出的后台任务见
// lxc_template_task.go 与 lxc_archive_task.go）。
package container

import (
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// CloneLXCContainer 克隆 LXC 容器（同步入口，供内部调用；HTTP 走 CloneLXCContainerTask）。
func (s *Service) CloneLXCContainer(opt lxcapi.CloneContainerOptions) (lxcapi.CloneContainerResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return lxcapi.CloneContainerResult{}, err
	}
	return lxcapi.CloneContainer(opt)
}
