package upstream

import (
	"errors"
	"time"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// NodeRepo 上游后端节点数据访问。
type NodeRepo struct{}

// NewNode 创建节点仓储。
func NewNode() *NodeRepo { return &NodeRepo{} }

// Create 新增节点。
func (r *NodeRepo) Create(m *upstreamdata.Node) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = uint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// Update 全量更新节点。
func (r *NodeRepo) Update(m *upstreamdata.Node) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = uint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按查询条件删除节点。
func (r *NodeRepo) Delete(query *upstreamdata.NodeQueryRequest) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return buildNodeQuery(dbx, query).Delete(&upstreamdata.Node{}).Error
}

// UpdateStatus 更新节点在线状态字段。
func (r *NodeRepo) UpdateStatus(id uint, online string, lastCheckAt uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&upstreamdata.Node{}).Where(`id = ?`, id).
		Updates(map[string]interface{}{`online`: online, `last_check_at`: lastCheckAt}).Error
}

// GetBy 按查询条件取单条节点；未找到返回 errors.ErrNotFound。
func (r *NodeRepo) GetBy(query *upstreamdata.NodeQueryRequest) (*upstreamdata.Node, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &upstreamdata.Node{}
	if err := buildNodeQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询节点（Size<0 不分页）。
func (r *NodeRepo) List(query *upstreamdata.NodeQueryRequest) ([]*upstreamdata.Node, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildNodeQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*upstreamdata.Node{}
	if err := db.Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListByUpstreamIds 批量查询多个上游的节点（一次查询，避免逐上游 N+1）。
func (r *NodeRepo) ListByUpstreamIds(upstreamIds []uint) (map[uint][]*upstreamdata.Node, error) {
	result := map[uint][]*upstreamdata.Node{}
	if len(upstreamIds) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*upstreamdata.Node{}
	if err := dbx.Model(&upstreamdata.Node{}).
		Where(`upstream_id IN ?`, upstreamIds).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UpstreamId] = append(result[row.UpstreamId], row)
	}
	return result, nil
}

// buildNodeQuery 组装节点查询条件。
func buildNodeQuery(db *gorm.DB, query *upstreamdata.NodeQueryRequest) *gorm.DB {
	if query == nil {
		query = &upstreamdata.NodeQueryRequest{}
	}
	db = db.Model(&upstreamdata.Node{})
	if query.ID != nil {
		db = db.Where(`id = ?`, *query.ID)
	}
	if query.UpstreamID != nil {
		db = db.Where(`upstream_id = ?`, *query.UpstreamID)
	}
	if query.Status != nil && *query.Status != `` {
		db = db.Where(`status = ?`, *query.Status)
	}
	if query.Online != nil && *query.Online != `` {
		db = db.Where(`online = ?`, *query.Online)
	}
	if query.Name != nil && *query.Name != `` {
		db = db.Where(`name = ?`, *query.Name)
	}
	if query.LikeAddress != `` {
		db = db.Where(`address LIKE ?`, `%`+query.LikeAddress+`%`)
	}
	if len(query.UpstreamIDs) > 0 {
		db = db.Where(`upstream_id IN ?`, query.UpstreamIDs)
	}
	return db
}
