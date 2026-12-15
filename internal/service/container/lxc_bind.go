// lxc_bind.go LXC 宿主机目录绑定挂载服务入口。
package container

import (
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// ListLXCBinds 列出 LXC 容器的宿主机目录绑定挂载。
func (s *Service) ListLXCBinds(name string) ([]containermodel.LXCBindMount, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return nil, err
	}
	return lxcapi.ListContainerBinds(strings.TrimSpace(name))
}

// PreviewLXCBind 只读预览新增 / 切换读写 / 移除一条 LXC 目录绑定。
func (s *Service) PreviewLXCBind(opt containermodel.LXCBindPreviewOptions) (containermodel.LXCBindPreviewResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCBindPreviewResult{}, err
	}
	return lxcapi.PreviewContainerBind(opt)
}

// AddLXCBind 新增 LXC 宿主机目录绑定挂载。
func (s *Service) AddLXCBind(opt containermodel.LXCBindMountAddOptions) (containermodel.LXCBindMountActionResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	return lxcapi.AddContainerBind(opt)
}

// RemoveLXCBind 移除 LXC 宿主机目录绑定挂载。
func (s *Service) RemoveLXCBind(opt containermodel.LXCBindMountRemoveOptions) (containermodel.LXCBindMountActionResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCBindMountActionResult{}, err
	}
	return lxcapi.RemoveContainerBind(opt)
}
