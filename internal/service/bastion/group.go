// group.go 堡垒机分组管理业务。
//
// 分组为独立实体（支持空分组），主机通过 group_uuid 关联：
//   - 创建：名称唯一校验后落库；
//   - 重命名：主机按 uuid 关联，改名无需级联；
//   - 删除：清空组内主机的分组引用（主机本身不受影响）；
//   - 列表：返回分组及其主机数。
package bastion

import (
	"errors"
	"strings"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sshhrepo "cnb.cool/liumou178/GoPanel/internal/repository/sshhost"

	"go.uber.org/zap"
)

// ErrGroupNotFound 分组不存在
var ErrGroupNotFound = errors.New(`目标分组不存在`)

// ErrGroupConflict 分组名称重复
var ErrGroupConflict = errors.New(`分组名称已存在`)

// GroupList 分组列表（含主机数）
func (s *Service) GroupList() ([]*bastiondata.GroupItem, error) {
	rows, err := sshhrepo.New().GroupList()
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// GroupCreate 创建分组
func (s *Service) GroupCreate(name string) (*bastiondata.GroupItem, error) {
	name = strings.TrimSpace(name)
	if strings.Compare(name, ``) == 0 || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}
	if _, err := sshhrepo.New().GroupFindByName(name); err == nil {
		return nil, ErrGroupConflict
	} else if err != berrors.ErrNotFound {
		return nil, err
	}
	m, err := sshhrepo.New().GroupCreate(name)
	if err != nil {
		logger.Error(`创建堡垒机分组失败`, zap.String(`name`, name), zap.Error(err))
		return nil, err
	}
	return &bastiondata.GroupItem{Id: m.Id, Uuid: m.Uuid, Name: m.Name}, nil
}

// GroupRename 重命名分组（主机按 uuid 关联，无需级联）
func (s *Service) GroupRename(id uint, newName string) (*bastiondata.GroupItem, error) {
	newName = strings.TrimSpace(newName)
	if strings.Compare(newName, ``) == 0 || len([]rune(newName)) > 100 {
		return nil, ErrInvalidInput
	}
	if g, err := sshhrepo.New().GroupFindByName(newName); err == nil && g.Id != id {
		return nil, ErrGroupConflict
	} else if err != nil && err != berrors.ErrNotFound {
		return nil, err
	}
	if err := sshhrepo.New().GroupRename(id, newName); err != nil {
		logger.Error(`重命名堡垒机分组失败`, zap.Uint(`id`, id), zap.String(`name`, newName), zap.Error(err))
		return nil, err
	}
	return &bastiondata.GroupItem{Id: id, Name: newName}, nil
}

// GroupDelete 删除分组（组内主机分组清空，主机保留）
func (s *Service) GroupDelete(id uint) error {
	if err := sshhrepo.New().GroupDelete(id); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return ErrGroupNotFound
		}
		logger.Error(`删除堡垒机分组失败`, zap.Uint(`id`, id), zap.Error(err))
		return err
	}
	return nil
}
