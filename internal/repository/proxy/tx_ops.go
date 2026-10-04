// 反向代理聚合事务操作：Create/Update 带绑定重建、Delete 带绑定清除，
// 事务边界内聚在仓储层。
package proxy

import (
	"errors"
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
		return replaceBinds(tx, m.Uuid, binds)
	})
}

// TxUpdate 在同一事务内更新反向代理并重建绑定列表。
func (r *Repo) TxUpdate(uuid string, m *proxydata.ReverseProxy, binds []proxydata.BindItem) error {
	return store.WithTx(func(tx *gorm.DB) error {
		old := &proxydata.ReverseProxy{}
		if err := tx.Where(`uuid = ?`, uuid).First(old).Error; err != nil {
			return err
		}
		m.Id = old.Id
		m.Uuid = uuid
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		return replaceBinds(tx, uuid, binds)
	})
}

// TxCreateWithUpstream 站点与上游组（含节点资源与绑定关系）同一事务写入
// （本地配置导入链路使用：解析出的站点与后端节点原子落库）。
// nodes 为解析出的后端明细（名称/地址/端口）：节点按地址+端口复用已有
// 资源（无则创建），上游与节点间写入 upstream_node_bind 绑定。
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
			node := nodes[i]
			node.Id = 0
			node.ApplyDefaults()
			existing := &upstreamdata.Node{}
			err := tx.Where(`address = ? AND port = ?`, node.Address, node.Port).First(existing).Error
			if err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				if err := tx.Create(&node).Error; err != nil {
					return err
				}
				existing = &node
			}
			bind := upstreamdata.NodeBind{UpstreamUuid: upstream.Uuid, NodeUuid: existing.Uuid}
			bind.ApplyDefaults()
			if err := tx.Create(&bind).Error; err != nil {
				return err
			}
		}
		return tx.Create(&proxydata.UpstreamBind{ProxyUuid: m.Uuid, UpstreamUuid: upstream.Uuid}).Error
	})
}

// TxDelete 在同一事务内删除反向代理及其全部绑定。
func (r *Repo) TxDelete(uuid string) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := tx.Where(`proxy_uuid = ?`, uuid).Delete(&proxydata.UpstreamBind{}).Error; err != nil {
			return err
		}
		return tx.Where(`uuid = ?`, uuid).Delete(&proxydata.ReverseProxy{}).Error
	})
}

// replaceBinds 先删后插：以提交的绑定列表整体替换指定代理的绑定。
func replaceBinds(tx *gorm.DB, proxyUuid string, binds []proxydata.BindItem) error {
	if err := tx.Where(`proxy_uuid = ?`, proxyUuid).Delete(&proxydata.UpstreamBind{}).Error; err != nil {
		return err
	}
	for _, b := range binds {
		row := &proxydata.UpstreamBind{
			ProxyUuid:    proxyUuid,
			UpstreamUuid: b.UpstreamUuid,
			Weight:       b.Weight,
			Backup:       b.Backup,
		}
		if err := tx.Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}
