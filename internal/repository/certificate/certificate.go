// Package certificate SSL 证书仓储。
//
// 迁移自 backend/repository/certificate_repository.go：
// DB 经 store.GetDB 获取，查询条件与旧行为一致。
package certificate

import (
	"errors"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo SSL 证书数据访问。
type Repo struct{}

// New 创建证书仓储。
func New() *Repo { return &Repo{} }

// Create 新增证书，回填主键。
func (r *Repo) Create(m *certificatedata.Certificate) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	m.Created = util.ToUint(time.Now().Unix())
	return dbx.Create(m).Error
}

// Update 全量更新证书。
func (r *Repo) Update(m *certificatedata.Certificate) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// DeleteByUuid 按全局标识删除证书。
func (r *Repo) DeleteByUuid(uuid string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Where(`uuid = ?`, uuid).Delete(&certificatedata.Certificate{}).Error
}

// GetBy 按查询条件取单条证书；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *certificatedata.QueryRequest) (*certificatedata.Certificate, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &certificatedata.Certificate{}
	if err := buildCertificateQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询证书。
func (r *Repo) List(query *certificatedata.QueryRequest) ([]*certificatedata.Certificate, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildCertificateQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*certificatedata.Certificate{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListAll 返回全部证书（站点引用选择与统计用）。
func (r *Repo) ListAll() ([]*certificatedata.Certificate, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*certificatedata.Certificate{}
	if err := dbx.Model(&certificatedata.Certificate{}).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *certificatedata.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildCertificateQuery(dbx, query).Count(&total).Error
	return total, err
}

// ListExpiring 返回 days 天内到期（含已过期）的证书，按到期时间升序，最多 limit 条。
// 只取展示所需列，不加载证书 PEM——调用方是 AI 概览这类只需名称/域名/到期日的场景。
func (r *Repo) ListExpiring(days, limit int) ([]*certificatedata.Certificate, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	deadline := util.ToUint(time.Now().AddDate(0, 0, days).Unix())
	rows := []*certificatedata.Certificate{}
	err = dbx.Model(&certificatedata.Certificate{}).
		Select(`uuid`, `name`, `domains`, `not_after`).
		Where(`not_after > 0 AND not_after <= ?`, deadline).
		Order(`not_after ASC`).Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// NameMap 返回 uuid → 证书名称的映射（站点清单等只读摘要用，不加载证书 PEM）。
func (r *Repo) NameMap() (map[string]string, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*certificatedata.Certificate{}
	if err = dbx.Model(&certificatedata.Certificate{}).Select(`uuid`, `name`).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Uuid] = row.Name
	}
	return out, nil
}

// CountExpired 统计已过期证书数量（设置了到期时间且已到期）。
func (r *Repo) CountExpired() (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&certificatedata.Certificate{}).
		Where(`not_after > 0 AND not_after <= ?`, util.ToUint(time.Now().Unix())).
		Count(&total).Error
	return total, err
}

// buildCertificateQuery 构造证书查询条件。
func buildCertificateQuery(db *gorm.DB, query *certificatedata.QueryRequest) *gorm.DB {
	tx := db.Model(&certificatedata.Certificate{})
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
	if query.Source != nil && strings.Compare(*query.Source, ``) != 0 {
		tx = tx.Where(`source = ?`, *query.Source)
	}
	if strings.Compare(query.Keyword, ``) != 0 {
		like := `%` + query.Keyword + `%`
		tx = tx.Where(`name LIKE ? OR domains LIKE ?`, like, like)
	}
	return tx
}
