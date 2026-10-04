// 上游聚合事务操作：Create/Update 带绑定关系重建、Delete 带绑定解除，
// 事务边界内聚在仓储层（service 无需感知 tx 句柄）。
// 节点是全局基础资源：删除上游只解除绑定，不删除节点本身。
package upstream

import (
	"time"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// TxCreate 在同一事务内创建上游并写入节点绑定列表。
func (r *UpstreamRepo) TxCreate(m *upstreamdata.Upstream, binds []upstreamdata.NodeBind) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := txCreate(tx, m); err != nil {
			return err
		}
		return NewNodeBind().TxReplace(tx, m.Uuid, binds)
	})
}

// TxUpdate 在同一事务内更新上游并重建绑定列表。
func (r *UpstreamRepo) TxUpdate(uuid string, m *upstreamdata.Upstream, binds []upstreamdata.NodeBind) error {
	return store.WithTx(func(tx *gorm.DB) error {
		old := &upstreamdata.Upstream{}
		if err := tx.Where(`uuid = ?`, uuid).First(old).Error; err != nil {
			return err
		}
		m.Id = old.Id
		m.Uuid = uuid
		m.Updated = uint(time.Now().Unix())
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		return NewNodeBind().TxReplace(tx, uuid, binds)
	})
}

// TxDelete 在同一事务内删除上游（绑定、上游本体），返回解除的绑定数。
// 绑定的节点是全局资源，不随上游删除。
func (r *UpstreamRepo) TxDelete(uuid string) (int64, error) {
	var unbound int64
	err := store.WithTx(func(tx *gorm.DB) error {
		res := tx.Where(`upstream_uuid = ?`, uuid).Delete(&proxydata.UpstreamBind{})
		if res.Error != nil {
			return res.Error
		}
		unbound = res.RowsAffected
		if err := tx.Where(`upstream_uuid = ?`, uuid).Delete(&upstreamdata.NodeBind{}).Error; err != nil {
			return err
		}
		return tx.Where(`uuid = ?`, uuid).Delete(&upstreamdata.Upstream{}).Error
	})
	return unbound, err
}

// txCreate 事务内创建上游并回填主键。
func txCreate(tx *gorm.DB, m *upstreamdata.Upstream) error {
	m.Id = 0
	m.Created = uint(time.Now().Unix())
	return tx.Create(m).Error
}
