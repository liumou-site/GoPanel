// lxc_archive.go LXC 模板、克隆与导出服务入口。
package container

import (
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// CreateLXCTemplate 把 LXC 容器制作为本地模板镜像。
func (s *Service) CreateLXCTemplate(opt lxcapi.TemplateContainerOptions) (lxcapi.TemplateContainerResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return lxcapi.TemplateContainerResult{}, err
	}
	return lxcapi.CreateContainerTemplate(opt)
}

// CloneLXCContainer 克隆 LXC 容器。
func (s *Service) CloneLXCContainer(opt lxcapi.CloneContainerOptions) (lxcapi.CloneContainerResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return lxcapi.CloneContainerResult{}, err
	}
	return lxcapi.CloneContainer(opt)
}

// ExportLXCContainer 导出 LXC 容器 rootfs 归档。
func (s *Service) ExportLXCContainer(name string) (lxcapi.ExportContainerResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return lxcapi.ExportContainerResult{}, err
	}
	return lxcapi.ExportContainerRootfs(name)
}
