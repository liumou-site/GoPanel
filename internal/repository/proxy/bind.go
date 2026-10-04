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
func (r *BindRepo) DeleteByProxy(proxyID uint) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	res := dbx.Where(`proxy_id = ?`, proxyID).Delete(&proxydata.UpstreamBind{})
	return res.RowsAffected, res.Error
}

// DeleteByUpstream 删除指定上游的全部绑定，返回受影响行数。
func (r *BindRepo) DeleteByUpstream(upstreamID uint) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	res := dbx.Where(`upstream_id = ?`, upstreamID).Delete(&proxydata.UpstreamBind{})
	return res.RowsAffected, res.Error
}

// ListByProxy 查询指定代理的绑定列表（按 id 升序）。
func (r *BindRepo) ListByProxy(proxyID uint) ([]*proxydata.UpstreamBind, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.UpstreamBind{}
	if err := dbx.Where(`proxy_id = ?`, proxyID).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByProxyIds 批量查询多个代理的绑定（一次查询，避免逐代理 N+1）。
func (r *BindRepo) ListByProxyIds(proxyIDs []uint) (map[uint][]*proxydata.UpstreamBind, error) {
	result := map[uint][]*proxydata.UpstreamBind{}
	if len(proxyIDs) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.UpstreamBind{}
	if err := dbx.Where(`proxy_id IN ?`, proxyIDs).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ProxyId] = append(result[row.ProxyId], row)
	}
	return result, nil
}

// CountByProxy 统计指定代理的绑定数量。
func (r *BindRepo) CountByProxy(proxyID uint) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&proxydata.UpstreamBind{}).Where(`proxy_id = ?`, proxyID).Count(&total).Error
	return total, err
}

// CountByUpstream 统计指定上游被绑定的数量。
func (r *BindRepo) CountByUpstream(upstreamID uint) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = dbx.Model(&proxydata.UpstreamBind{}).Where(`upstream_id = ?`, upstreamID).Count(&total).Error
	return total, err
}

// CountByProxyIds 批量统计多个代理的绑定数（一次查询，避免逐代理 N+1）。
func (r *BindRepo) CountByProxyIds(proxyIDs []uint) (map[uint]int64, error) {
	result := map[uint]int64{}
	if len(proxyIDs) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	type countRow struct {
		ProxyId uint  // 代理 ID
		Total   int64 // 绑定数量
	}
	rows := []countRow{}
	if err := dbx.Model(&proxydata.UpstreamBind{}).
		Select(`proxy_id, COUNT(*) AS total`).
		Where(`proxy_id IN ?`, proxyIDs).Group(`proxy_id`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ProxyId] = row.Total
	}
	return result, nil
}

// ListByUpstreamIds 批量查询绑定到指定上游的反向代理（上游 → 站点反查，
// 已安装应用展示代理访问地址用）。
func (r *BindRepo) ListByUpstreamIds(upstreamIDs []uint) (map[uint][]*proxydata.UpstreamBind, error) {
	result := map[uint][]*proxydata.UpstreamBind{}
	if len(upstreamIDs) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*proxydata.UpstreamBind{}
	if err := dbx.Where(`upstream_id IN ?`, upstreamIDs).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UpstreamId] = append(result[row.UpstreamId], row)
	}
	return result, nil
}
