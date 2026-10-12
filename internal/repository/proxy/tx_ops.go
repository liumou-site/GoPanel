// 反向代理聚合事务操作：Create/Update/Delete，
// 事务边界内聚在仓储层（上游组与节点绑定的联动写入同在此层）。
package proxy

import (
	"errors"
	"time"

	proxydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/store"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// TxCreateWithUpstream 站点与上游组（含节点资源与绑定关系）同一事务写入
// （本地配置导入/扫描链路使用：解析出的站点与后端节点原子落库）。
// nodes 为解析出的后端明细（名称/地址/端口）：节点按地址+端口复用已有
// 资源（无则创建），上游与节点间写入 upstream_node_bind 绑定；
// 站点经 upstream_uuid 直挂该上游组。
func (r *Repo) TxCreateWithUpstream(m *proxydata.ReverseProxy, upstream *upstreamdata.Upstream,
	nodes []upstreamdata.Node) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Id = 0
		m.Created = util.ToUint(time.Now().Unix())
		if upstream == nil {
			return tx.Create(m).Error
		}
		if err := tx.Create(upstream).Error; err != nil {
			return err
		}
		m.UpstreamUuid = upstream.Uuid
		if err := tx.Create(m).Error; err != nil {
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
		return nil
	})
}

// TxDelete 在同一事务内删除反向代理（单上游模型下站点行自带绑定，无独立绑定行）。
func (r *Repo) TxDelete(uuid string) error {
	return store.WithTx(func(tx *gorm.DB) error {
		return tx.Where(`uuid = ?`, uuid).Delete(&proxydata.ReverseProxy{}).Error
	})
}
