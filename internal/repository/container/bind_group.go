// bind_group.go LXC 绑定组持久化。
package container

import (
	"errors"
	"fmt"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
)

// BindGroupRepo 绑定组仓储。
type BindGroupRepo struct{}

// NewBindGroupRepo 创建绑定组仓储。
func NewBindGroupRepo() *BindGroupRepo { return &BindGroupRepo{} }

// List 返回全部绑定组（含条目，按名称排序）。
func (r *BindGroupRepo) List() ([]containerdata.LXCBindGroup, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []containerdata.LXCBindGroup
	if err := dbx.Order(`name ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		items, err := listBindGroupItems(dbx, rows[i].ID)
		if err != nil {
			return nil, err
		}
		rows[i].Items = items
	}
	return rows, nil
}

// Get 按 ID 查询绑定组；不存在返回 nil, nil。
func (r *BindGroupRepo) Get(id uint) (*containerdata.LXCBindGroup, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var row containerdata.LXCBindGroup
	err = dbx.Where(`id = ?`, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items, err := listBindGroupItems(dbx, id)
	if err != nil {
		return nil, err
	}
	row.Items = items
	return &row, nil
}

// NameExists 判断绑定组名称是否已存在（大小写不敏感）；excludeID 用于更新时排除自身。
func (r *BindGroupRepo) NameExists(name string, excludeID uint) (bool, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return false, err
	}
	query := dbx.Model(&containerdata.LXCBindGroup{}).Where(`LOWER(name) = LOWER(?)`, strings.TrimSpace(name))
	if excludeID > 0 {
		query = query.Where(`id <> ?`, excludeID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// Create 新建绑定组及其条目。
func (r *BindGroupRepo) Create(group *containerdata.LXCBindGroup) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := tx.Create(group).Error; err != nil {
			return err
		}
		return replaceBindGroupItems(tx, group)
	})
}

// Update 更新绑定组字段并整体替换条目。
func (r *BindGroupRepo) Update(group *containerdata.LXCBindGroup) error {
	return store.WithTx(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&containerdata.LXCBindGroup{}).Where(`id = ?`, group.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf(`绑定组 %d 不存在`, group.ID)
		}
		if err := tx.Model(&containerdata.LXCBindGroup{}).Where(`id = ?`, group.ID).Updates(map[string]interface{}{
			`name`:        group.Name,
			`description`: group.Description,
		}).Error; err != nil {
			return err
		}
		if err := tx.Where(`group_id = ?`, group.ID).Delete(&containerdata.LXCBindGroupItem{}).Error; err != nil {
			return err
		}
		return replaceBindGroupItems(tx, group)
	})
}

// Delete 删除绑定组及其条目。
func (r *BindGroupRepo) Delete(id uint) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := tx.Where(`group_id = ?`, id).Delete(&containerdata.LXCBindGroupItem{}).Error; err != nil {
			return err
		}
		return tx.Where(`id = ?`, id).Delete(&containerdata.LXCBindGroup{}).Error
	})
}

// listBindGroupItems 查询一个组的条目。
func listBindGroupItems(dbx *gorm.DB, groupID uint) ([]containerdata.LXCBindGroupItem, error) {
	items := make([]containerdata.LXCBindGroupItem, 0)
	err := dbx.Where(`group_id = ?`, groupID).Order(`sort ASC, id ASC`).Find(&items).Error
	return items, err
}

// replaceBindGroupItems 按当前 Items 重建组条目并回填 ID。
func replaceBindGroupItems(tx *gorm.DB, group *containerdata.LXCBindGroup) error {
	for i := range group.Items {
		group.Items[i].ID = 0
		group.Items[i].GroupID = group.ID
		group.Items[i].Sort = i
		if err := tx.Create(&group.Items[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
