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

// NodeRepo 后端节点资源数据访问（全局基础资产，与上游经绑定关系关联）。
type NodeRepo struct{}

// NewNode 创建节点仓储。
func NewNode() *NodeRepo { return &NodeRepo{} }

// Create 新增节点。
func (r *NodeRepo) Create(m *upstreamdata.Node) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Created = util.ToUint(time.Now().Unix())
	m.Id = 0
	return dbx.Create(m).Error
}

// Update 全量更新节点。
func (r *NodeRepo) Update(m *upstreamdata.Node) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	m.Updated = util.ToUint(time.Now().Unix())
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
func (r *NodeRepo) UpdateStatus(uuid string, online enum.Online, lastCheckAt uint) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&upstreamdata.Node{}).Where(`uuid = ?`, uuid).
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

// GetByAddressPort 按地址与端口取节点（导入/自动创建复用判断用）。
func (r *NodeRepo) GetByAddressPort(address string, port int) (*upstreamdata.Node, error) {
	return r.GetBy(&upstreamdata.NodeQueryRequest{Address: &address, Port: &port})
}

// Count 统计节点数量（query 为空时全量）。
func (r *NodeRepo) Count(query *upstreamdata.NodeQueryRequest) (int64, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = buildNodeQuery(dbx, query).Count(&total).Error
	return total, err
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

// ListByAppIdents 按来源应用标识批量查询节点（商店应用端口自动创建的后端
// 节点；已安装应用的域名访问地址关联用）。空入参返回空结果。
func (r *NodeRepo) ListByAppIdents(idents []string) ([]*upstreamdata.Node, error) {
	rows := []*upstreamdata.Node{}
	if len(idents) == 0 {
		return rows, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	if err := dbx.Where(`app_ident IN ?`, idents).Order(`id ASC`).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByUuids 批量取节点（key 为uuid；一次查询供绑定关系解析用）。
func (r *NodeRepo) ListByUuids(uuids []string) (map[string]*upstreamdata.Node, error) {
	result := map[string]*upstreamdata.Node{}
	if len(uuids) == 0 {
		return result, nil
	}
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	rows := []*upstreamdata.Node{}
	if err := dbx.Where(`uuid IN ?`, uuids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.Uuid] = row
	}
	return result, nil
}

// buildNodeQuery 组装节点查询条件。
func buildNodeQuery(db *gorm.DB, query *upstreamdata.NodeQueryRequest) *gorm.DB {
	if query == nil {
		query = &upstreamdata.NodeQueryRequest{}
	}
	db = db.Model(&upstreamdata.Node{})
	if strings.Compare(query.Uuid, ``) != 0 {
		db = db.Where(`uuid = ?`, query.Uuid)
	}
	if len(query.Uuids) > 0 {
		db = db.Where(`uuid IN ?`, query.Uuids)
	}
	if query.ID != nil {
		db = db.Where(`id = ?`, *query.ID)
	}
	if query.Address != nil {
		db = db.Where(`address = ?`, *query.Address)
	}
	if query.Port != nil {
		db = db.Where(`port = ?`, *query.Port)
	}
	if query.Status != nil && strings.Compare(*query.Status, ``) != 0 {
		db = db.Where(`status = ?`, *query.Status)
	}
	if query.Protocol != nil && strings.Compare(*query.Protocol, ``) != 0 {
		db = db.Where(`protocol = ?`, *query.Protocol)
	}
	if query.Online != nil && strings.Compare(*query.Online, ``) != 0 {
		db = db.Where(`online = ?`, *query.Online)
	}
	if query.Name != nil && strings.Compare(*query.Name, ``) != 0 {
		db = db.Where(`name = ?`, *query.Name)
	}
	if strings.Compare(query.LikeName, ``) != 0 {
		db = db.Where(`name LIKE ?`, `%`+query.LikeName+`%`)
	}
	if strings.Compare(query.LikeAddress, ``) != 0 {
		db = db.Where(`address LIKE ?`, `%`+query.LikeAddress+`%`)
	}
	if query.AppIdent != nil && strings.Compare(*query.AppIdent, ``) != 0 {
		db = db.Where(`app_ident = ?`, *query.AppIdent)
	}
	return db
}
