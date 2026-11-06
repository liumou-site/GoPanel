// Package sshfsmount SSHFS 挂载配置仓储（GORM）。
// DB 经 store.GetDB 获取；安装记录按挂载点唯一由服务层校验，本层不做唯一约束。
package sshfsmount

import (
	"errors"
	"time"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	sshfsdata "cnb.cool/liumou178/GoPanel/internal/model/sshfs"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo SSHFS 挂载配置数据访问。
type Repo struct{}

// New 创建仓储。
func New() *Repo { return &Repo{} }

// Create 新增配置。
func (r *Repo) Create(m *sshfsdata.Mount) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	m.Updated = m.Created
	return dbx.Create(m).Error
}

// Update 全量更新配置。
func (r *Repo) Update(m *sshfsdata.Mount) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Get 按 ID 取单条；未找到返回 berrors.ErrNotFound。
func (r *Repo) Get(id uint) (*sshfsdata.Mount, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &sshfsdata.Mount{}
	if err := dbx.First(m, `id = ?`, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 全部配置（按创建顺序）。
func (r *Repo) List() ([]*sshfsdata.Mount, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	list := make([]*sshfsdata.Mount, 0, 8)
	if err := dbx.Order(`id ASC`).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// StatusUpdate 运行状态更新参数（检查 / 挂载 / 卸载后的结论落库）。
type StatusUpdate struct {
	Status    string // mounted / unmounted
	Reason    string // 最近一次检查 / 操作的结论
	CheckedAt int64  // 最近检查时间（Unix 秒）
	MountedAt int64  // 最近成功挂载时间（Unix 秒）
}

// UpdateStatus 更新运行状态字段。
func (r *Repo) UpdateStatus(id uint, u StatusUpdate) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	updates := map[string]any{
		`status`:     u.Status,
		`reason`:     u.Reason,
		`checked_at`: u.CheckedAt,
		`mounted_at`: u.MountedAt,
	}
	return dbx.Model(&sshfsdata.Mount{}).Where(`id = ?`, id).Updates(updates).Error
}

// Delete 按 ID 删除配置。
func (r *Repo) Delete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&sshfsdata.Mount{}, `id = ?`, id).Error
}
