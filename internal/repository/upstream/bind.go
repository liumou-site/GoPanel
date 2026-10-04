package upstream

import (
	"time"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// NodeBindRepo 上游与后端节点的绑定关系数据访问。
// 绑定是上游消费节点资源的方式：权重/备用在绑定上配置，
// 上游编辑按「整体重建」语义维护绑定列表。
type NodeBindRepo struct{}

// NewNodeBind 创建绑定关系仓储。
func NewNodeBind() *NodeBindRepo { return &NodeBindRepo{} }

// ListByUpstreamIds 批量查询多个上游的绑定（一次查询避免 N+1，按绑定顺序返回）。
func (r *NodeBindRepo) ListByUpstreamIds(upstreamIds []uint) (map[uint][]*upstreamdata.NodeBind, error) {
	result := map[uint][]*upstreamdata.NodeBind{}
	if len(upstreamIds) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*upstreamdata.NodeBind{}
	if err := dbx.Model(&upstreamdata.NodeBind{}).
		Where(`upstream_id IN ?`, upstreamIds).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UpstreamId] = append(result[row.UpstreamId], row)
	}
	return result, nil
}

// CountByNodeIds 统计各节点被绑定的上游数（删除节点前的占用检查）。
func (r *NodeBindRepo) CountByNodeIds(nodeIds []uint) (map[uint]int64, error) {
	result := map[uint]int64{}
	if len(nodeIds) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	type countRow struct {
		NodeId uint  `gorm:"column:node_id"`
		Total  int64 `gorm:"column:total"`
	}
	rows := []countRow{}
	if err := dbx.Model(&upstreamdata.NodeBind{}).
		Select(`node_id, COUNT(DISTINCT upstream_id) AS total`).
		Where(`node_id IN ?`, nodeIds).
		Group(`node_id`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.NodeId] = row.Total
	}
	return result, nil
}

// TxReplace 在同一事务内整体重建指定上游的绑定列表（先删后插）。
func (r *NodeBindRepo) TxReplace(tx *gorm.DB, upstreamID uint, binds []upstreamdata.NodeBind) error {
	if err := tx.Where(`upstream_id = ?`, upstreamID).Delete(&upstreamdata.NodeBind{}).Error; err != nil {
		return err
	}
	for i := range binds {
		bind := binds[i]
		bind.Id = 0
		bind.UpstreamId = upstreamID
		bind.ApplyDefaults()
		bind.Created = uint(time.Now().Unix())
		if err := tx.Create(&bind).Error; err != nil {
			return err
		}
	}
	return nil
}
