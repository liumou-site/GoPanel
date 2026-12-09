// tx_ops.go 镜像仓库带引擎绑定的事务操作。
package registry

import (
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/registry"
	"cnb.cool/liumou178/GoPanel/internal/store"
	"cnb.cool/liumou178/GoPanel/internal/util"

	"gorm.io/gorm"
)

// TxCreate 在同一事务内创建仓库并写入引擎绑定。
func (r *Repo) TxCreate(m *registry.Registry, engines []string) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Id = 0
		m.Created = util.ToUint(time.Now().Unix())
		m.Updated = m.Created
		if err := tx.Create(m).Error; err != nil {
			return err
		}
		return NewEngineBind().TxReplace(tx, m.Id, engines)
	})
}

// TxUpdate 在同一事务内更新仓库并整体重建引擎绑定。
func (r *Repo) TxUpdate(m *registry.Registry, engines []string) error {
	return store.WithTx(func(tx *gorm.DB) error {
		m.Updated = util.ToUint(time.Now().Unix())
		if err := tx.Save(m).Error; err != nil {
			return err
		}
		return NewEngineBind().TxReplace(tx, m.Id, engines)
	})
}

// TxDelete 在同一事务内删除仓库及其引擎绑定。
func (r *Repo) TxDelete(id uint) error {
	return store.WithTx(func(tx *gorm.DB) error {
		if err := NewEngineBind().DeleteForRegistry(tx, id); err != nil {
			return err
		}
		return tx.Delete(&registry.Registry{}, id).Error
	})
}
