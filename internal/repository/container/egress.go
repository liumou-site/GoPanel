// Package container 容器域数据访问。
package container

import (
	"errors"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
)

// EgressRepo 容器出站隔离策略仓储。
type EgressRepo struct{}

// EgressRenameParams 容器改名后迁移策略所需的字段。
type EgressRenameParams struct {
	Engine      string
	OldName     string
	NewName     string
	RuleTag     string
	ContainerID string
	IPv4        string
	IPv6        string
}

// NewEgressRepo 创建出站隔离策略仓储。
func NewEgressRepo() *EgressRepo { return &EgressRepo{} }

// List 返回全部已开启策略。
func (r *EgressRepo) List() ([]containerdata.EgressPolicy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []containerdata.EgressPolicy
	return rows, dbx.Order(`engine ASC, container_name ASC`).Find(&rows).Error
}

// Find 按引擎与容器名查询策略；不存在返回 nil, nil。
func (r *EgressRepo) Find(engine, name string) (*containerdata.EgressPolicy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var row containerdata.EgressPolicy
	err = dbx.Where(`engine = ? AND container_name = ?`, engine, name).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByContainerID 按当前容器 ID 查询策略；不存在返回 nil, nil。
func (r *EgressRepo) FindByContainerID(id string) (*containerdata.EgressPolicy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var row containerdata.EgressPolicy
	err = dbx.Where(`container_id = ?`, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Upsert 按 (engine, container_name) 新增或更新策略。
func (r *EgressRepo) Upsert(p *containerdata.EgressPolicy) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	var old containerdata.EgressPolicy
	err = dbx.Where(`engine = ? AND container_name = ?`, p.Engine, p.ContainerName).First(&old).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dbx.Create(p).Error
	}
	if err != nil {
		return err
	}
	p.ID = old.ID
	return dbx.Model(&old).Updates(map[string]interface{}{
		`container_id`: p.ContainerID,
		`rule_tag`:     p.RuleTag,
		`ipv4`:         p.IPv4,
		`ipv6`:         p.IPv6,
	}).Error
}

// Delete 删除指定容器策略（不存在不报错）。
func (r *EgressRepo) Delete(engine, name string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`engine = ? AND container_name = ?`, engine, name).
		Delete(&containerdata.EgressPolicy{}).Error
}

// DeleteByID 按策略主键删除（用于容器删除后的兜底清理）。
func (r *EgressRepo) DeleteByID(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Delete(&containerdata.EgressPolicy{}, id).Error
}

// Rename 容器改名后迁移策略标识与规则备注（保持同一行，不产生重复策略）。
func (r *EgressRepo) Rename(p EgressRenameParams) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&containerdata.EgressPolicy{}).
		Where(`engine = ? AND container_name = ?`, p.Engine, p.OldName).
		Updates(map[string]interface{}{
			`container_name`: p.NewName,
			`container_id`:   p.ContainerID,
			`rule_tag`:       p.RuleTag,
			`ipv4`:           p.IPv4,
			`ipv6`:           p.IPv6,
		}).Error
}
