// lxc_disk.go LXC 容器磁盘容量查询与扩容服务入口。
//
// 只在当前引擎为 LXC 时放开：扩容会停止/启动容器并改动宿主机 LXC 配置，
// 不能让 Docker 等其它引擎调用。
package container

import (
	"strings"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

func requireLXCServiceEngine() error {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return err
	}
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return errNotLXCEngine
	}
	return nil
}

// LXCContainerDisk 查询 LXC 容器磁盘容量。
func (s *Service) LXCContainerDisk(name string) (lxcapi.DiskInfo, error) {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return lxcapi.DiskInfo{}, err
	}
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return lxcapi.DiskInfo{}, errNotLXCEngine
	}
	return lxcapi.InspectContainerDisk(strings.TrimSpace(name))
}

// ResizeLXCContainerDisk 扩容 LXC 容器磁盘。
func (s *Service) ResizeLXCContainerDisk(opt lxcapi.DiskResizeOptions) (lxcapi.DiskResizeResult, error) {
	target, err := resolveEngineTarget(``)
	if err != nil {
		return lxcapi.DiskResizeResult{}, err
	}
	if !strings.EqualFold(target.Kind, settingsdata.KindLXC) {
		return lxcapi.DiskResizeResult{}, errNotLXCEngine
	}
	return lxcapi.ResizeContainerDisk(opt)
}

// ListLXCDisks 列出 LXC 容器附加磁盘。
func (s *Service) ListLXCDisks(name string) ([]containermodel.LXCDiskInfo, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return nil, err
	}
	return lxcapi.ListContainerDisks(strings.TrimSpace(name))
}

// CreateLXCDisk 创建 LXC 附加磁盘。
func (s *Service) CreateLXCDisk(opt containermodel.LXCDiskCreateOptions) (containermodel.LXCDiskActionResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	return lxcapi.CreateContainerDisk(opt)
}

// AttachLXCDisk 挂载 LXC 附加磁盘。
func (s *Service) AttachLXCDisk(opt containermodel.LXCDiskAttachOptions) (containermodel.LXCDiskActionResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	return lxcapi.AttachContainerDisk(opt)
}

// DetachLXCDisk 卸载 LXC 附加磁盘。
func (s *Service) DetachLXCDisk(opt containermodel.LXCDiskDetachOptions) (containermodel.LXCDiskActionResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	return lxcapi.DetachContainerDisk(opt)
}

// RemoveLXCDisk 删除 LXC 附加磁盘。
func (s *Service) RemoveLXCDisk(opt containermodel.LXCDiskRemoveOptions) (containermodel.LXCDiskActionResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCDiskActionResult{}, err
	}
	return lxcapi.RemoveContainerDisk(opt)
}
