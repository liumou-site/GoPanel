// Package sshhost 堡垒机 SSH 主机仓储。
//
// 迁移自 backend/repository/sshhost_repository.go：
// DB 经 store.GetDB 获取，查询条件按 uuid 关联。
package sshhost

import (
	"errors"
	"strings"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo SSH 主机数据访问。
type Repo struct{}

// New 创建主机仓储。
func New() *Repo { return &Repo{} }

// Create 新增主机。
func (r *Repo) Create(m *bastiondata.Host) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Update 全量更新主机。
func (r *Repo) Update(m *bastiondata.Host) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// UpdateStatus 按uuid更新连通性状态（状态、最近检测时间与失败原因）。
func (r *Repo) UpdateStatus(uuid, status, lastErr string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&bastiondata.Host{}).Where(`uuid = ?`, uuid).Updates(map[string]interface{}{
		`status`:        status,
		`last_check_at`: util.ToUint(time.Now().Unix()),
		`last_error`:    lastErr,
	}).Error
}

// Delete 按查询条件删除主机。
func (r *Repo) Delete(query *bastiondata.QueryRequest) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return buildSshHostQuery(dbx, query).Delete(&bastiondata.Host{}).Error
}

// GetBy 按查询条件取单条主机；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *bastiondata.QueryRequest) (*bastiondata.Host, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &bastiondata.Host{}
	if err := buildSshHostQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *bastiondata.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildSshHostQuery(dbx, query).Count(&total).Error
	return total, err
}

// List 分页查询主机。
func (r *Repo) List(query *bastiondata.QueryRequest) ([]*bastiondata.Host, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildSshHostQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*bastiondata.Host{}
	if err := db.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// Groups 返回主机已使用的分组UUID列表（去重，供概览）。
func (r *Repo) Groups() ([]string, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	groups := []string{}
	err = dbx.Model(&bastiondata.Host{}).
		Distinct().Where(`group_uuid <> ''`).Order(`group_uuid ASC`).
		Pluck(`group_uuid`, &groups).Error
	return groups, err
}

// GroupList 返回分组列表（含各分组主机数，按 uuid 关联）。
func (r *Repo) GroupList() ([]*bastiondata.GroupItem, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*bastiondata.GroupItem{}
	err = dbx.Model(&bastiondata.HostGroup{}).
		Select(`ssh_host_group.id, ssh_host_group.uuid, ssh_host_group.name, COUNT(ssh_host.id) AS count`).
		Joins(`LEFT JOIN ssh_host ON ssh_host.group_uuid = ssh_host_group.uuid`).
		Group(`ssh_host_group.id, ssh_host_group.uuid, ssh_host_group.name`).
		Order(`ssh_host_group.name ASC`).
		Scan(&rows).Error
	if rows == nil {
		rows = []*bastiondata.GroupItem{}
	}
	return rows, err
}

// GroupCreate 创建分组（名称唯一）。
func (r *Repo) GroupCreate(name string) (*bastiondata.HostGroup, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	now := util.ToUint(time.Now().Unix())
	m := &bastiondata.HostGroup{Name: name, Created: now, Updated: now}
	if err := dbx.Create(m).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// GroupRename 重命名分组（主机按 uuid 关联，改名不再需要级联主机）。
func (r *Repo) GroupRename(id uint, newName string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&bastiondata.HostGroup{}).
		Where(`id = ?`, id).
		Updates(map[string]interface{}{`name`: newName, `updated`: util.ToUint(time.Now().Unix())}).Error
}

// GroupDelete 删除分组并清空组内主机的分组引用（按 uuid）。
func (r *Repo) GroupDelete(id uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	g := &bastiondata.HostGroup{}
	if err := dbx.First(g, id).Error; err != nil {
		return err
	}
	return dbx.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&bastiondata.Host{}).
			Where(`group_uuid = ?`, g.Uuid).
			Update(`group_uuid`, ``).Error; err != nil {
			return err
		}
		return tx.Delete(&bastiondata.HostGroup{}, id).Error
	})
}

// GroupFindByName 按名称查询分组；未找到返回 berrors.ErrNotFound。
func (r *Repo) GroupFindByName(name string) (*bastiondata.HostGroup, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	g := &bastiondata.HostGroup{}
	if err := dbx.Where(`name = ?`, name).First(g).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return g, nil
}

// GroupFindByUuid 按全局标识查询分组；未找到返回 berrors.ErrNotFound。
func (r *Repo) GroupFindByUuid(uuid string) (*bastiondata.HostGroup, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	g := &bastiondata.HostGroup{}
	if err := dbx.Where(`uuid = ?`, uuid).First(g).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return g, nil
}

// buildSshHostQuery 构造主机查询条件。
func buildSshHostQuery(db *gorm.DB, query *bastiondata.QueryRequest) *gorm.DB {
	tx := db.Model(&bastiondata.Host{})
	if query == nil {
		return tx
	}
	if strings.Compare(query.Uuid, ``) != 0 {
		tx = tx.Where(`uuid = ?`, query.Uuid)
	}
	if query.Name != nil && strings.Compare(*query.Name, ``) != 0 {
		tx = tx.Where(`name = ?`, *query.Name)
	}
	if strings.Compare(query.GroupUuid, ``) != 0 {
		tx = tx.Where(`group_uuid = ?`, query.GroupUuid)
	}
	if query.Status != nil && strings.Compare(*query.Status, ``) != 0 {
		tx = tx.Where(`status = ?`, *query.Status)
	}
	if strings.Compare(query.LikeName, ``) != 0 {
		tx = tx.Where(`name LIKE ?`, `%`+query.LikeName+`%`)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`name LIKE ? OR host LIKE ? OR username LIKE ?`, like, like, like)
	}
	return tx
}
