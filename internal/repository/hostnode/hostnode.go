// Package hostnode 多主机节点仓储。
//
// 迁移自 backend/repository/hostnode_repository.go：
// DB 经 store.GetDB 获取，查询条件与旧行为一致。
package hostnode

import (
	"errors"
	"strings"
	"time"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 多主机节点数据访问。
type Repo struct{}

// New 创建节点仓储。
func New() *Repo { return &Repo{} }

// Create 新增节点。
// Ready 数据库连接是否就绪（周期探测未就绪时静默跳过）。
func (r *Repo) Ready() error {
	_, err := store.GetDB()
	return err
}

func (r *Repo) Create(m *hostnodedata.HostNode) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// Update 全量更新节点。
func (r *Repo) Update(m *hostnodedata.HostNode) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// UpdateFields 按列更新节点（避免全量 Save 把凭据列一起写回）。
func (r *Repo) UpdateFields(uuid string, fields map[string]interface{}) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&hostnodedata.HostNode{}).Where(`uuid = ?`, uuid).Updates(fields).Error
}

// UpdateStatus 更新节点状态（在线状态、版本与最后检查时间）。
func (r *Repo) UpdateStatus(p *hostnodedata.StatusUpdate) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&hostnodedata.HostNode{}).Where(`uuid = ?`, p.Uuid).Updates(map[string]interface{}{
		`status`:        p.Status,
		`version`:       p.Version,
		`os`:            p.OS,
		`arch`:          p.Arch,
		`last_check_at`: p.LastCheckAt,
	}).Error
}

// UpdateUpgrade 回写节点的升级检查结果（最新版本 / 是否可升级 / 检查时间）。
//
// 刻意用 map 形式的 Updates 精确指定列：节点记录同时被探测回写、超时监控等多条
// 路径更新，Save 全量写回会把本函数没读到的字段一并覆盖。
func (r *Repo) UpdateUpgrade(uuid, latestVersion string, upgradable bool, checkedAt uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&hostnodedata.HostNode{}).Where(`uuid = ?`, uuid).Updates(map[string]interface{}{
		`latest_version`:   latestVersion,
		`upgradable`:       upgradable,
		`upgrade_check_at`: checkedAt,
	}).Error
}

// Delete 按查询条件删除节点。
func (r *Repo) Delete(query *hostnodedata.QueryRequest) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return buildHostNodeQuery(dbx, query).Delete(&hostnodedata.HostNode{}).Error
}

// GetBy 按查询条件取单条节点；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *hostnodedata.QueryRequest) (*hostnodedata.HostNode, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &hostnodedata.HostNode{}
	if err := buildHostNodeQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *hostnodedata.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildHostNodeQuery(dbx, query).Count(&total).Error
	return total, err
}

// List 分页查询节点。
func (r *Repo) List(query *hostnodedata.QueryRequest) ([]*hostnodedata.HostNode, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildHostNodeQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*hostnodedata.HostNode{}
	if err := db.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// buildHostNodeQuery 构造节点查询条件。
func buildHostNodeQuery(db *gorm.DB, query *hostnodedata.QueryRequest) *gorm.DB {
	tx := db.Model(&hostnodedata.HostNode{})
	if query == nil {
		return tx
	}
	if query.Uuid != nil && strings.Compare(*query.Uuid, ``) != 0 {
		tx = tx.Where(`uuid = ?`, *query.Uuid)
	}
	if query.Name != nil && strings.Compare(*query.Name, ``) != 0 {
		tx = tx.Where(`name = ?`, *query.Name)
	}
	if query.Status != nil && strings.Compare(*query.Status, ``) != 0 {
		tx = tx.Where(`status = ?`, *query.Status)
	}
	if strings.Compare(query.LikeName, ``) != 0 {
		tx = tx.Where(`name LIKE ?`, `%`+query.LikeName+`%`)
	}
	return tx
}
