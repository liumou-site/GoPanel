package proxy

import (
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// BindRepo 反向代理与上游绑定关系数据访问。
type BindRepo struct{}

// NewBind 创建绑定关系仓储。
func NewBind() *BindRepo { return &BindRepo{} }

// Create 新增绑定关系。
func (r *BindRepo) Create(m *proxydata.UpstreamBind) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Id = 0
	return dbx.Create(m).Error
}

// DeleteByProxy 删除指定代理的全部绑定，返回受影响行数。
func (r *BindRepo) DeleteByProxy(proxyUuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	res := dbx.Where(`proxy_uuid = ?`, proxyUuid).Delete(&proxydata.UpstreamBind{})
	return res.RowsAffected, res.Error
}

// DeleteByUpstream 删除指定上游的全部绑定，返回受影响行数。
func (r *BindRepo) DeleteByUpstream(upstreamUuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	res := dbx.Where(`upstream_uuid = ?`, upstreamUuid).Delete(&proxydata.UpstreamBind{})
	return res.RowsAffected, res.Error
}

// ListByProxy 查询指定代理的绑定列表（按 id 升序）。
func (r *BindRepo) ListByProxy(proxyUuid string) ([]*proxydata.UpstreamBind, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.UpstreamBind{}
	if err := dbx.Where(`proxy_uuid = ?`, proxyUuid).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByProxyUuids 批量查询多个代理的绑定（一次查询，避免逐代理 N+1）。
func (r *BindRepo) ListByProxyUuids(proxyUuids []string) (map[string][]*proxydata.UpstreamBind, error) {
	result := map[string][]*proxydata.UpstreamBind{}
	if len(proxyUuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.UpstreamBind{}
	if err := dbx.Where(`proxy_uuid IN ?`, proxyUuids).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ProxyUuid] = append(result[row.ProxyUuid], row)
	}
	return result, nil
}

// CountByProxy 统计指定代理的绑定数量。
func (r *BindRepo) CountByProxy(proxyUuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&proxydata.UpstreamBind{}).Where(`proxy_uuid = ?`, proxyUuid).Count(&total).Error
	return total, err
}

// CountByUpstream 统计指定上游被绑定的数量。
func (r *BindRepo) CountByUpstream(upstreamUuid string) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&proxydata.UpstreamBind{}).Where(`upstream_uuid = ?`, upstreamUuid).Count(&total).Error
	return total, err
}

// CountByProxyUuids 批量统计多个代理的绑定数（一次查询，避免逐代理 N+1）。
func (r *BindRepo) CountByProxyUuids(proxyUuids []string) (map[string]int64, error) {
	result := map[string]int64{}
	if len(proxyUuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	type countRow struct {
		ProxyUuid string // 代理 UUID
		Total     int64  // 绑定数量
	}
	rows := []countRow{}
	if err := dbx.Model(&proxydata.UpstreamBind{}).
		Select(`proxy_uuid, COUNT(*) AS total`).
		Where(`proxy_uuid IN ?`, proxyUuids).Group(`proxy_uuid`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ProxyUuid] = row.Total
	}
	return result, nil
}

// ListByUpstreamUuids 批量查询绑定到指定上游的反向代理（上游 → 站点反查，
// 已安装应用展示代理访问地址用）。
func (r *BindRepo) ListByUpstreamUuids(upstreamUuids []string) (map[string][]*proxydata.UpstreamBind, error) {
	result := map[string][]*proxydata.UpstreamBind{}
	if len(upstreamUuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.UpstreamBind{}
	if err := dbx.Where(`upstream_uuid IN ?`, upstreamUuids).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UpstreamUuid] = append(result[row.UpstreamUuid], row)
	}
	return result, nil
}
