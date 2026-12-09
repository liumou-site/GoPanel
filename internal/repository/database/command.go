// command.go 数据库终端快捷命令的数据访问。
//
// 内置预设不落库（由 service 层按类型合并），这里只管用户自定义命令。
package database

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// CommandRepo 快捷命令仓储。
type CommandRepo struct{}

// NewCommand 创建快捷命令仓储。
func NewCommand() *CommandRepo { return &CommandRepo{} }

// List 按类型列出自定义命令（空类型=全部），按 sort/id 稳定排序。
func (r *CommandRepo) List(dbType string) ([]*dbmodel.DBQuickCommand, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	tx := dbx.Model(&dbmodel.DBQuickCommand{})
	if strings.Compare(dbType, ``) != 0 {
		tx = tx.Where(`db_type = ?`, dbType)
	}
	rows := make([]*dbmodel.DBQuickCommand, 0)
	if err := tx.Order(`sort ASC, id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// GetBy 按 uuid 取单条；未找到返回 berrors.ErrNotFound。
func (r *CommandRepo) GetBy(uuid string) (*dbmodel.DBQuickCommand, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dbmodel.DBQuickCommand{}
	if err := dbx.Where(`uuid = ?`, uuid).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// Create 新增自定义命令（Uuid 由全局回调填 UUIDv7）。
func (r *CommandRepo) Create(m *dbmodel.DBQuickCommand) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Builtin = false
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Update 全量更新自定义命令。
func (r *CommandRepo) Update(m *dbmodel.DBQuickCommand) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Builtin = false
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按 uuid 删除自定义命令。
func (r *CommandRepo) Delete(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dbmodel.DBQuickCommand{}).Error
}
