// lxc_bind_group.go LXC 绑定组服务。
//
// 绑定组是独立的模板配置，服务层负责名称/描述/条目校验与持久化；
// 真正写入容器配置由 lxcapi 完成，避免把宿主机文件操作混进业务层。
package container

import (
	"fmt"
	"strings"
	"unicode/utf8"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"
	"cnb.cool/liumou178/GoPanel/internal/service/container/lxcapi"
)

// ListLXCBindGroups 列出全部绑定组。
func (s *Service) ListLXCBindGroups() ([]containermodel.LXCBindGroup, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return nil, err
	}
	return containerrepo.NewBindGroupRepo().List()
}

// CreateLXCBindGroup 新建绑定组。
func (s *Service) CreateLXCBindGroup(opt containermodel.LXCBindGroupSaveOptions) (*containermodel.LXCBindGroup, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return nil, err
	}
	group, err := buildLXCBindGroup(opt)
	if err != nil {
		return nil, err
	}
	exists, err := containerrepo.NewBindGroupRepo().NameExists(group.Name, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf(`绑定组名称 %s 已存在`, group.Name)
	}
	if err := containerrepo.NewBindGroupRepo().Create(group); err != nil {
		return nil, err
	}
	return group, nil
}

// UpdateLXCBindGroup 更新绑定组。
func (s *Service) UpdateLXCBindGroup(opt containermodel.LXCBindGroupSaveOptions) (*containermodel.LXCBindGroup, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return nil, err
	}
	if opt.ID == 0 {
		return nil, fmt.Errorf(`绑定组 ID 不能为空`)
	}
	group, err := buildLXCBindGroup(opt)
	if err != nil {
		return nil, err
	}
	group.ID = opt.ID
	repo := containerrepo.NewBindGroupRepo()
	exists, err := repo.NameExists(group.Name, opt.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf(`绑定组名称 %s 已存在`, group.Name)
	}
	if err := repo.Update(group); err != nil {
		return nil, err
	}
	return group, nil
}

// DeleteLXCBindGroup 删除绑定组。
func (s *Service) DeleteLXCBindGroup(id uint) error {
	if err := requireLXCServiceEngine(); err != nil {
		return err
	}
	if id == 0 {
		return fmt.Errorf(`绑定组 ID 不能为空`)
	}
	return containerrepo.NewBindGroupRepo().Delete(id)
}

// loadBindGroupForApply 读取绑定组并映射为 lxcapi 可用的条目，执行与预览共用。
func loadBindGroupForApply(groupID uint) (*containermodel.LXCBindGroup, []containermodel.LXCBindMount, error) {
	group, err := containerrepo.NewBindGroupRepo().Get(groupID)
	if err != nil {
		return nil, nil, err
	}
	if group == nil {
		return nil, nil, fmt.Errorf(`绑定组 %d 不存在`, groupID)
	}
	binds := make([]containermodel.LXCBindMount, 0, len(group.Items))
	for _, item := range group.Items {
		binds = append(binds, containermodel.LXCBindMount{Source: item.Source, Target: item.Target, ReadOnly: item.ReadOnly})
	}
	return group, binds, nil
}

// PreviewLXCBindGroupApply 只读预览绑定组应用到容器的变更。
func (s *Service) PreviewLXCBindGroupApply(opt containermodel.LXCBindGroupApplyOptions) (containermodel.LXCBindGroupApplyPreviewResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCBindGroupApplyPreviewResult{}, err
	}
	group, binds, err := loadBindGroupForApply(opt.GroupID)
	if err != nil {
		return containermodel.LXCBindGroupApplyPreviewResult{}, err
	}
	res, err := lxcapi.PreviewBindGroupApply(strings.TrimSpace(opt.Name), binds)
	if err != nil {
		return containermodel.LXCBindGroupApplyPreviewResult{}, err
	}
	res.GroupID = group.ID
	res.GroupName = group.Name
	return res, nil
}

// ApplyLXCBindGroup 把绑定组复制到指定容器。
func (s *Service) ApplyLXCBindGroup(opt containermodel.LXCBindGroupApplyOptions) (containermodel.LXCBindGroupApplyResult, error) {
	if err := requireLXCServiceEngine(); err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	group, binds, err := loadBindGroupForApply(opt.GroupID)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	res, err := lxcapi.ApplyContainerBindGroup(strings.TrimSpace(opt.Name), binds)
	if err != nil {
		return containermodel.LXCBindGroupApplyResult{}, err
	}
	res.GroupID = group.ID
	res.GroupName = group.Name
	return res, nil
}

// buildLXCBindGroup 校验元数据与条目并构造持久化对象。
func buildLXCBindGroup(opt containermodel.LXCBindGroupSaveOptions) (*containermodel.LXCBindGroup, error) {
	name := strings.TrimSpace(opt.Name)
	if name == `` {
		return nil, fmt.Errorf(`绑定组名称不能为空`)
	}
	if utf8.RuneCountInString(name) > 64 {
		return nil, fmt.Errorf(`绑定组名称最多 64 个字符`)
	}
	description := strings.TrimSpace(opt.Description)
	if utf8.RuneCountInString(description) > 255 {
		return nil, fmt.Errorf(`绑定组描述最多 255 个字符`)
	}
	binds, err := lxcapi.NormalizeBindGroupBinds(opt.Binds)
	if err != nil {
		return nil, fmt.Errorf(`绑定组条目不合法: %w`, err)
	}
	group := &containermodel.LXCBindGroup{Name: name, Description: description}
	group.Items = make([]containermodel.LXCBindGroupItem, 0, len(binds))
	for _, bind := range binds {
		group.Items = append(group.Items, containermodel.LXCBindGroupItem{
			Source: bind.Source, Target: bind.Target, ReadOnly: bind.ReadOnly,
		})
	}
	return group, nil
}
