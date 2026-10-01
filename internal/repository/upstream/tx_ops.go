// 上游聚合事务操作：Create/Update 带节点重建、Delete 带绑定解除，
// 事务边界内聚在仓储层（service 无需感知 tx 句柄）。
package upstream

import (
	"time"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// TxCreate 在同一事务内创建上游并重建节点列表。
func (r *UpstreamRepo) TxCreate(m *upstreamdata.Upstream, nodes []upstreamdata.Node) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := txCreate(tx, m); err != nil {
			return err
		}
		return replaceNodes(tx, m.Id, nodes)
	})
}

// TxUpdate 在同一事务内更新上游并重建节点列表。
func (r *UpstreamRepo) TxUpdate(id uint, m *upstreamdata.Upstream, nodes []upstreamdata.Node) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Id = id
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		return replaceNodes(tx, id, nodes)
	})
}

// TxDelete 在同一事务内删除上游（绑定、节点、上游本体），返回解除的绑定数。
func (r *UpstreamRepo) TxDelete(id uint) (int64, error) {
	var unbound int64
	err := store.WithTx(func(tx *gorm.DB) error {
		res := tx.Where(`upstream_id = ?`, id).Delete(&proxydata.UpstreamBind{})
		if res.Error != nil {
			return res.Error
		}
		unbound = res.RowsAffected
		if err := tx.Where(`upstream_id = ?`, id).Delete(&upstreamdata.Node{}).Error; err != nil {
			return err
		}
		return tx.Delete(&upstreamdata.Upstream{}, id).Error
	})
	return unbound, err
}

// txCreate 事务内创建上游并回填主键。
func txCreate(tx *gorm.DB, m *upstreamdata.Upstream) error {
	m.Id = 0
	m.Created = uint(time.Now().Unix())
	return tx.Create(m).Error
}

// replaceNodes 先删后插：以提交的节点列表整体替换指定上游的节点。
func replaceNodes(tx *gorm.DB, upstreamID uint, nodes []upstreamdata.Node) error {
	if err := tx.Where(`upstream_id = ?`, upstreamID).Delete(&upstreamdata.Node{}).Error; err != nil {
		return err
	}
	for i := range nodes {
		node := nodes[i]
		node.Id = 0
		node.UpstreamId = upstreamID
		node.ApplyDefaults()
		if err := tx.Create(&node).Error; err != nil {
			return err
		}
	}
	return nil
}
