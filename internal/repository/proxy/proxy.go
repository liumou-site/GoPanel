// Package proxy 反向代理与上游绑定关系仓储。
//
// 迁移自 backend/repository/proxy_repository.go 与 proxy_bind_repository.go：
// DB 经 store.GetDB 获取，查询条件与旧行为一致。
package proxy

import (
	"errors"
	"strings"
	"time"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Repo 反向代理数据访问。
type Repo struct{}

// New 创建反向代理仓储。
func New() *Repo { return &Repo{} }

// Create 新增反向代理，回填主键。
func (r *Repo) Create(m *proxydata.ReverseProxy) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// Update 全量更新反向代理。
func (r *Repo) Update(m *proxydata.ReverseProxy) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按查询条件删除反向代理。
func (r *Repo) Delete(query *proxydata.QueryRequest) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return buildProxyQuery(dbx, query).Delete(&proxydata.ReverseProxy{}).Error
}

// GetBy 按查询条件取单条反向代理；未找到返回 berrors.ErrNotFound。
func (r *Repo) GetBy(query *proxydata.QueryRequest) (*proxydata.ReverseProxy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &proxydata.ReverseProxy{}
	if err := buildProxyQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询反向代理。
func (r *Repo) List(query *proxydata.QueryRequest) ([]*proxydata.ReverseProxy, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildProxyQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*proxydata.ReverseProxy{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListByIDs 按主键批量查询反向代理（已安装应用关联展示用，键为站点 ID）。
func (r *Repo) ListByUuids(uuids []string) (map[string]*proxydata.ReverseProxy, error) {
	result := map[string]*proxydata.ReverseProxy{}
	if len(uuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.ReverseProxy{}
	if err := dbx.Where(`uuid IN ?`, uuids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.Uuid] = row
	}
	return result, nil
}

// Count 按查询条件统计。
func (r *Repo) Count(query *proxydata.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildProxyQuery(dbx, query).Count(&total).Error
	return total, err
}

// CertReferenceCounts 统计各证书被站点引用的次数（证书 UUID → 次数，未引用的不在结果中）。
func (r *Repo) CertReferenceCounts() (map[string]int, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		CertUuid string // 证书 UUID
		Total    int    // 被引用次数
	}
	err = dbx.Model(&proxydata.ReverseProxy{}).
		Select(`ssl_cert_uuid AS cert_uuid, COUNT(*) AS total`).
		Where(`ssl_cert_uuid <> ''`).
		Group(`ssl_cert_uuid`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(rows))
	for _, row := range rows {
		counts[row.CertUuid] = row.Total
	}
	return counts, nil
}

// CountByCert 统计引用指定证书的代理数量（删除证书前的引用校验）。
func (r *Repo) CountByCert(certUuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&proxydata.ReverseProxy{}).
		Where(`ssl_cert_uuid = ?`, certUuid).Count(&total).Error
	return total, err
}

// ListByCert 列出引用指定证书的反向代理站点（证书续期成功后自动重载用）。
func (r *Repo) ListByCert(certUuid string) ([]*proxydata.ReverseProxy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.ReverseProxy{}
	if err := dbx.Model(&proxydata.ReverseProxy{}).
		Where(`ssl_cert_uuid = ?`, certUuid).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByUpstreamUuids 列出绑定指定上游组的反向代理站点（应用访问地址关联用）。
func (r *Repo) ListByUpstreamUuids(upstreamUuids []string) ([]*proxydata.ReverseProxy, error) {
	rows := []*proxydata.ReverseProxy{}
	if len(upstreamUuids) == 0 {
		return rows, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	if err := dbx.Model(&proxydata.ReverseProxy{}).
		Where(`upstream_uuid IN ?`, upstreamUuids).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListAll 返回全部代理（导出/端点冲突校验用，不分页）。
func (r *Repo) ListAll() ([]*proxydata.ReverseProxy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.ReverseProxy{}
	if err := dbx.Model(&proxydata.ReverseProxy{}).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// buildProxyQuery 构造代理查询条件。
func buildProxyQuery(db *gorm.DB, query *proxydata.QueryRequest) *gorm.DB {
	tx := db.Model(&proxydata.ReverseProxy{})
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
	if query.Type != nil && strings.Compare(*query.Type, ``) != 0 {
		tx = tx.Where(`type = ?`, *query.Type)
	}
	if query.Status != nil && strings.Compare(*query.Status, ``) != 0 {
		tx = tx.Where(`status = ?`, *query.Status)
	}
	if strings.Compare(query.LikeName, ``) != 0 {
		tx = tx.Where(`name LIKE ?`, `%`+query.LikeName+`%`)
	}
	if strings.Compare(query.LikeDomain, ``) != 0 {
		tx = tx.Where(`domain LIKE ?`, `%`+query.LikeDomain+`%`)
	}
	if query.DeployTarget != nil && strings.Compare(*query.DeployTarget, ``) != 0 {
		tx = tx.Where(`deploy_target = ?`, *query.DeployTarget)
	}
	if query.ConfFile != nil && strings.Compare(*query.ConfFile, ``) != 0 {
		tx = tx.Where(`conf_file = ?`, *query.ConfFile)
	}
	return tx
}
