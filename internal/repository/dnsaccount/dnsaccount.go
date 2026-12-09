// Package dnsaccount 云平台 DNS 账号仓储。
//
// 迁移自 backend/repository/dns_account_repository.go：
// DB 经 store.GetDB 获取，查询条件与旧行为一致。
package dnsaccount

import (
	"errors"
	"strings"
	"time"

	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 云平台 DNS 账号数据访问。
type Repo struct{}

// New 创建账号仓储。
func New() *Repo { return &Repo{} }

// Create 新增账号，回填主键。
func (r *Repo) Create(m *dnsaccountdata.Account) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Update 全量更新账号。
func (r *Repo) Update(m *dnsaccountdata.Account) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// DeleteByUuid 按全局标识删除账号。
func (r *Repo) DeleteByUuid(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&dnsaccountdata.Account{}).Error
}

// GetBy 按查询条件取单条账号；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *dnsaccountdata.QueryRequest) (*dnsaccountdata.Account, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &dnsaccountdata.Account{}
	if err := buildDNSAccountQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询账号。
func (r *Repo) List(query *dnsaccountdata.QueryRequest) ([]*dnsaccountdata.Account, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildDNSAccountQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*dnsaccountdata.Account{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *dnsaccountdata.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildDNSAccountQuery(dbx, query).Count(&total).Error
	return total, err
}

// UpdateConnStatus 回写连接状态（只更新状态相关列，避免覆盖凭据与其它字段）。
func (r *Repo) UpdateConnStatus(p *dnsaccountdata.ConnStatusParams) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	res := dbx.Model(&dnsaccountdata.Account{}).Where(`uuid = ?`, p.Uuid).Updates(map[string]interface{}{
		`conn_status`:  p.Status,
		`conn_message`: p.Message,
		`conn_latency`: p.Latency,
		`conn_checked`: p.Checked,
		`updated`:      time.Now().Unix(),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return berrors.ErrNotFound
	}
	return nil
}

// ListAll 列出全部账号（后台定时检测与「全部检测」使用）。
func (r *Repo) ListAll() ([]*dnsaccountdata.Account, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*dnsaccountdata.Account{}
	if err := dbx.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CountEnabled 启用状态的账号数量（按厂商）。
func (r *Repo) CountEnabled(provider string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&dnsaccountdata.Account{}).
		Where(`provider = ? AND enabled = ?`, provider, `on`).Count(&total).Error
	return total, err
}

// buildDNSAccountQuery 构造账号查询条件。
func buildDNSAccountQuery(db *gorm.DB, query *dnsaccountdata.QueryRequest) *gorm.DB {
	tx := db.Model(&dnsaccountdata.Account{})
	if query == nil {
		return tx
	}
	if strings.Compare(query.Uuid, ``) != 0 {
		tx = tx.Where(`uuid = ?`, query.Uuid)
	}
	if query.ID != nil {
		tx = tx.Where(`id = ?`, *query.ID)
	}
	if query.Name != nil && strings.Compare(*query.Name, ``) != 0 {
		tx = tx.Where(`name = ?`, *query.Name)
	}
	if query.Provider != nil && strings.Compare(*query.Provider, ``) != 0 {
		tx = tx.Where(`provider = ?`, *query.Provider)
	}
	if query.Enabled != nil && strings.Compare(*query.Enabled, ``) != 0 {
		tx = tx.Where(`enabled = ?`, *query.Enabled)
	}
	if query.ConnStatus != nil && strings.Compare(*query.ConnStatus, ``) != 0 {
		tx = tx.Where(`conn_status = ?`, *query.ConnStatus)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`name LIKE ? OR access_key LIKE ?`, like, like)
	}
	return tx
}
