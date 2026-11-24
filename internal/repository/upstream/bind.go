package upstream

import (
	"time"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// NodeBindRepo 上游与后端节点的绑定关系数据访问。
// 绑定是上游消费节点资源的方式：权重/备用在绑定上配置，
// 上游编辑按「整体重建」语义维护绑定列表。
type NodeBindRepo struct{}

// NewNodeBind 创建绑定关系仓储。
func NewNodeBind() *NodeBindRepo { return &NodeBindRepo{} }

// ListByUpstreamUuids 批量查询多个上游的绑定（一次查询避免 N+1，按绑定顺序返回）。
func (r *NodeBindRepo) ListByUpstreamUuids(upstreamUuids []string) (map[string][]*upstreamdata.NodeBind, error) {
	result := map[string][]*upstreamdata.NodeBind{}
	if len(upstreamUuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*upstreamdata.NodeBind{}
	if err := dbx.Model(&upstreamdata.NodeBind{}).
		Where(`upstream_uuid IN ?`, upstreamUuids).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UpstreamUuid] = append(result[row.UpstreamUuid], row)
	}
	return result, nil
}

// ListByNodeUuids 按节点反查绑定关系（节点 → 上游组）。
// 用于定位「应用自动创建的后端节点被哪些上游引用」，空入参返回空结果。
func (r *NodeBindRepo) ListByNodeUuids(nodeUuids []string) ([]*upstreamdata.NodeBind, error) {
	rows := []*upstreamdata.NodeBind{}
	if len(nodeUuids) == 0 {
		return rows, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	if err := dbx.Model(&upstreamdata.NodeBind{}).
		Where(`node_uuid IN ?`, nodeUuids).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CountByNodeUuids 统计各节点被绑定的上游数（删除节点前的占用检查）。
func (r *NodeBindRepo) CountByNodeUuids(nodeUuids []string) (map[string]int64, error) {
	result := map[string]int64{}
	if len(nodeUuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	type countRow struct {
		NodeUuid string `gorm:"column:node_uuid"`
		Total    int64  `gorm:"column:total"`
	}
	rows := []countRow{}
	if err := dbx.Model(&upstreamdata.NodeBind{}).
		Select(`node_uuid, COUNT(DISTINCT upstream_uuid) AS total`).
		Where(`node_uuid IN ?`, nodeUuids).
		Group(`node_uuid`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.NodeUuid] = row.Total
	}
	return result, nil
}

// TxReplace 在同一事务内整体重建指定上游的绑定列表（先删后插）。
func (r *NodeBindRepo) TxReplace(tx *gorm.DB, upstreamUuid string, binds []upstreamdata.NodeBind) error {
	if err := tx.Where(`upstream_uuid = ?`, upstreamUuid).Delete(&upstreamdata.NodeBind{}).Error; err != nil {
		return err
	}
	for i := range binds {
		bind := binds[i]
		bind.Id = 0
		bind.UpstreamUuid = upstreamUuid
		bind.ApplyDefaults()
		bind.Created = util.ToUint(time.Now().Unix())
		if err := tx.Create(&bind).Error; err != nil {
			return err
		}
	}
	return nil
}
