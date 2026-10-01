// 反向代理聚合事务操作：Create/Update 带绑定重建、Delete 带绑定清除，
// 事务边界内聚在仓储层。
package proxy

import (
	"time"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// TxCreate 在同一事务内创建反向代理并重建绑定列表。
func (r *Repo) TxCreate(m *proxydata.ReverseProxy, binds []proxydata.BindItem) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Id = 0
		m.Created = uint(time.Now().Unix())
		if err := tx.Create(m).Error; err != nil {
			return err
		}
		return replaceBinds(tx, m.Id, binds)
	})
}

// TxUpdate 在同一事务内更新反向代理并重建绑定列表。
func (r *Repo) TxUpdate(id uint, m *proxydata.ReverseProxy, binds []proxydata.BindItem) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Id = id
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		return replaceBinds(tx, id, binds)
	})
}

// TxCreateWithUpstream 站点与上游组（含节点、绑定关系）同一事务写入
// （本地配置导入链路使用：解析出的站点与后端节点原子落库）。
func (r *Repo) TxCreateWithUpstream(m *proxydata.ReverseProxy, upstream *upstreamdata.Upstream,
	nodes []upstreamdata.Node) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Id = 0
		m.Created = uint(time.Now().Unix())
		if err := tx.Create(m).Error; err != nil {
			return err
		}
		if upstream == nil {
			return nil
		}
		if err := tx.Create(upstream).Error; err != nil {
			return err
		}
		for i := range nodes {
			nodes[i].UpstreamId = upstream.Id
			if err := tx.Create(&nodes[i]).Error; err != nil {
				return err
			}
		}
		return tx.Create(&proxydata.UpstreamBind{ProxyId: m.Id, UpstreamId: upstream.Id}).Error
	})
}

// TxDelete 在同一事务内删除反向代理及其全部绑定。
func (r *Repo) TxDelete(id uint) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := tx.Where(`proxy_id = ?`, id).Delete(&proxydata.UpstreamBind{}).Error; err != nil {
			return err
		}
		return tx.Delete(&proxydata.ReverseProxy{}, id).Error
	})
}

// replaceBinds 先删后插：以提交的绑定列表整体替换指定代理的绑定。
func replaceBinds(tx *gorm.DB, proxyID uint, binds []proxydata.BindItem) error {
	if err := tx.Where(`proxy_id = ?`, proxyID).Delete(&proxydata.UpstreamBind{}).Error; err != nil {
		return err
	}
	for _, b := range binds {
		row := &proxydata.UpstreamBind{
			ProxyId:    proxyID,
			UpstreamId: b.UpstreamId,
			Weight:     b.Weight,
			Backup:     b.Backup,
		}
		if err := tx.Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}
