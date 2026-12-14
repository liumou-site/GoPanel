// Package upstream 上游资产与后端节点仓储。
//
// 迁移自 backend/repository/upstream_repository.go 与 upstream_node_repository.go：
// DB 经 store.GetDB 获取，分页与查询条件保持旧行为一致。
package upstream

import (
	"errors"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"gorm.io/gorm"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// UpstreamRepo 上游资产数据访问。
type UpstreamRepo struct{}

// NewUpstream 创建上游仓储。
func NewUpstream() *UpstreamRepo { return &UpstreamRepo{} }

// Create 新增上游，回填主键。
func (r *UpstreamRepo) Create(m *upstreamdata.Upstream) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// Update 全量更新上游。
func (r *UpstreamRepo) Update(m *upstreamdata.Upstream) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
	return dbx.Save(m).Error
}

// Delete 按查询条件删除上游。
func (r *UpstreamRepo) Delete(query *upstreamdata.QueryRequest) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return buildUpstreamQuery(dbx, query).Delete(&upstreamdata.Upstream{}).Error
}

// UpdateStatus 更新上游在线状态字段。
func (r *UpstreamRepo) UpdateStatus(uuid string, online enum.Online, lastCheckAt uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&upstreamdata.Upstream{}).Where(`uuid = ?`, uuid).
		Updates(map[string]interface{}{`online`: online, `last_check_at`: lastCheckAt}).Error
}

// GetBy 按查询条件取单条上游；未找到返回 errors.ErrNotFound。
func (r *UpstreamRepo) GetBy(query *upstreamdata.QueryRequest) (*upstreamdata.Upstream, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &upstreamdata.Upstream{}
	if err := buildUpstreamQuery(dbx, query).First(m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, berrors.ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

// List 分页查询上游（Size<0 表示不分页），返回列表与总数。
func (r *UpstreamRepo) List(query *upstreamdata.QueryRequest) ([]*upstreamdata.Upstream, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	db := buildUpstreamQuery(dbx, query)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if query != nil && query.Size > 0 {
		db = db.Offset((query.Page - 1) * query.Size).Limit(query.Size)
	}
	rows := []*upstreamdata.Upstream{}
	if err := db.Order(`id DESC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListByAppIdents 按来源应用标识批量查询上游（已安装应用关联展示用）。
func (r *UpstreamRepo) ListByAppIdents(idents []string) ([]*upstreamdata.Upstream, int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, 0, err
	}
	rows := []*upstreamdata.Upstream{}
	if err := dbx.Where(`app_ident IN ?`, idents).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, int64(len(rows)), nil
}

// Count 按查询条件统计。
func (r *UpstreamRepo) Count(query *upstreamdata.QueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildUpstreamQuery(dbx, query).Count(&total).Error
	return total, err
}

// buildUpstreamQuery 组装上游查询条件。
func buildUpstreamQuery(db *gorm.DB, query *upstreamdata.QueryRequest) *gorm.DB {
	db = db.Model(&upstreamdata.Upstream{})
	if query == nil {
		return db
	}
	if strings.Compare(query.Uuid, ``) != 0 {
		db = db.Where(`uuid = ?`, query.Uuid)
	}
	if query.ID != nil {
		db = db.Where(`id = ?`, *query.ID)
	}
	if query.Name != nil && strings.Compare(*query.Name, ``) != 0 {
		db = db.Where(`name = ?`, *query.Name)
	}
	if query.Status != nil && strings.Compare(*query.Status, ``) != 0 {
		db = db.Where(`status = ?`, *query.Status)
	}
	if query.Online != nil && strings.Compare(*query.Online, ``) != 0 {
		db = db.Where(`online = ?`, *query.Online)
	}
	if query.Protocol != nil && strings.Compare(*query.Protocol, ``) != 0 {
		// 协议属于后端节点：上游列表按「是否绑定了该协议节点」过滤
		db = db.Where(`uuid IN (SELECT DISTINCT b.upstream_uuid FROM upstream_node_bind b
			JOIN upstream_node n ON n.uuid = b.node_uuid WHERE n.protocol = ?)`, *query.Protocol)
	}
	if len(query.Uuids) > 0 {
		db = db.Where(`uuid IN ?`, query.Uuids)
	}
	if query.AppIdent != nil && strings.Compare(*query.AppIdent, ``) != 0 {
		db = db.Where(`app_ident = ?`, *query.AppIdent)
	}
	if strings.Compare(query.LikeName, ``) != 0 {
		db = db.Where(`name LIKE ?`, `%`+query.LikeName+`%`)
	}
	if strings.Compare(query.LikeNode, ``) != 0 {
		like := `%` + query.LikeNode + `%`
		// 节点是全局资源：经绑定关系（upstream_node_bind）反查引用该节点的上游
		db = db.Where(`uuid IN (SELECT b.upstream_uuid FROM upstream_node_bind b
			JOIN upstream_node n ON n.uuid = b.node_uuid
			WHERE n.name LIKE ? OR n.address LIKE ?)`, like, like)
	}
	return db
}
