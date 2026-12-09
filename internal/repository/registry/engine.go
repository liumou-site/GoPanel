// engine.go 镜像仓库与容器引擎绑定关系的读写。
package registry

import (
	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"gorm.io/gorm"
)

// NewEngineBind 创建绑定仓储。
func NewEngineBind() *EngineBind { return &EngineBind{} }

// EngineBind 仓库绑定关系数据访问。
type EngineBind struct{}

// ListByRegistryIDs 批量查询仓库绑定的引擎端点，返回 map[仓库ID]端点列表。
// 列表页一次查出所有绑定，避免逐行查询。
func (r *EngineBind) ListByRegistryIDs(ids []uint) (map[uint][]string, error) {
	out := make(map[uint][]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*registrydata.RegistryEngine{}
	if err := dbx.Where(`registry_id IN ?`, ids).Order(`engine ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.RegistryId] = append(out[row.RegistryId], row.Engine)
	}
	return out, nil
}

// ListRegistryIDsByEngine 查询绑定到指定端点的仓库 ID。
func (r *EngineBind) ListRegistryIDsByEngine(engine string) ([]uint, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*registrydata.RegistryEngine{}
	if err := dbx.Where(`engine = ?`, engine).Find(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.RegistryId)
	}
	return ids, nil
}

// TxReplace 在事务内整体重建一个仓库的绑定（先删后插，调用方保证去重）。
func (r *EngineBind) TxReplace(tx *gorm.DB, registryID uint, engines []string) error {
	if err := tx.Where(`registry_id = ?`, registryID).Delete(&registrydata.RegistryEngine{}).Error; err != nil {
		return err
	}
	for _, endpoint := range engines {
		if err := tx.Create(&registrydata.RegistryEngine{
			RegistryId: registryID, Engine: endpoint,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// DeleteForRegistry 在事务内删除一个仓库的全部绑定。
func (r *EngineBind) DeleteForRegistry(tx *gorm.DB, registryID uint) error {
	return tx.Where(`registry_id = ?`, registryID).Delete(&registrydata.RegistryEngine{}).Error
}
