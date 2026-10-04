// Package upstream 上游资产业务编排（不含 HTTP 语义）。
//
// 迁移自 backend/service/upstream_service.go：
// 事务经 repository Tx 聚合方法，节点与 dial 逻辑见同包 node.go / dial.go。
package upstream

import (
	"strings"
	"sync"
	"sync/atomic"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou.site/GoPanel/internal/repository/upstream"
	"cnb.cool/liumou.site/GoPanel/internal/util"
)

// ListItem 列表项：上游基本信息 + 节点数与 dial 汇总。
type ListItem struct {
	upstreamdata.Upstream        // 内嵌上游基础字段
	NodeCount             int    `json:"node_count"` // 后端节点数量
	Dial                  string `json:"dial"`       // dial 地址汇总
}

// WithNodes 上游及其后端节点。
type WithNodes struct {
	upstreamdata.Upstream                      // 内嵌上游基础字段
	Dial                  string               `json:"dial"`  // dial 地址汇总
	Nodes                 []*upstreamdata.Node `json:"nodes"` // 后端节点列表
}

// Service 上游资产服务。
type Service struct {
	up   *upstreamrepo.UpstreamRepo // 上游主表仓储
	node *upstreamrepo.NodeRepo     // 节点仓储
	bind *proxy.BindRepo            // 代理绑定关系仓储

	healthOnce sync.Once    // 后台巡检启动守卫（仅启动一次）
	sweepOnce  *atomic.Bool // 巡检进行中标记（上一轮未结束则跳过本轮）
}

// New 创建上游服务。
func New() *Service {
	return &Service{up: upstreamrepo.NewUpstream(), node: upstreamrepo.NewNode(), bind: proxy.NewBind()}
}

// List 分页查询上游（支持名称模糊筛选），并批量带出节点数与 dial。
func (s *Service) List(req *upstreamdata.QueryRequest) ([]ListItem, int64, error) {
	rows, total, err := s.up.List(req)
	if err != nil {
		return nil, 0, err
	}
	result := make([]ListItem, 0, len(rows))
	if len(rows) == 0 {
		return result, total, nil
	}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	dialMap, err := s.DialDetails(ids)
	if err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		detail := dialMap[row.Id]
		item := ListItem{Upstream: *row}
		if detail != nil {
			item.NodeCount = len(detail.Nodes)
			item.Dial = util.JoinDials(detail.Dials)
		}
		result = append(result, item)
	}
	return result, total, nil
}

// CountByName 按名称统计上游是否存在（自动创建幂等判断用）。
func (s *Service) CountByName(name string) (bool, error) {
	total, err := s.up.Count(&upstreamdata.QueryRequest{Name: &name})
	return total > 0, err
}

// ListEnabled 返回所有启用的上游及其节点（下拉选择用），不分页。
func (s *Service) ListEnabled() ([]WithNodes, error) {
	statusEnabled := `enabled`
	rows, _, err := s.up.List(&upstreamdata.QueryRequest{Status: &statusEnabled, Size: -1})
	if err != nil {
		return nil, err
	}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	dialMap, err := s.DialDetails(ids)
	if err != nil {
		return nil, err
	}
	result := make([]WithNodes, 0, len(rows))
	for _, row := range rows {
		detail := dialMap[row.Id]
		item := WithNodes{Upstream: *row}
		if detail != nil {
			item.Nodes = detail.Nodes
			item.Dial = util.JoinDials(detail.Dials)
		}
		result = append(result, item)
	}
	return result, nil
}

// Get 查询单个上游（含节点列表与 dial 汇总）。
func (s *Service) Get(id uint) (*WithNodes, error) {
	up, err := s.up.GetBy(&upstreamdata.QueryRequest{ID: &id})
	if err != nil {
		return nil, err
	}
	detail, err := s.loadDial(id)
	if err != nil {
		return nil, err
	}
	return &WithNodes{Upstream: *up, Nodes: detail.Nodes, Dial: util.JoinDials(detail.Dials)}, nil
}

// Create 新增上游（名称唯一性校验）与节点，同一事务完成；返回新上游 ID。
func (s *Service) Create(in *upstreamdata.SaveInput) (uint, error) {
	if len(strings.TrimSpace(in.Name)) == 0 {
		return 0, errors.ErrInvalidInput
	}
	exists, err := s.up.Count(&upstreamdata.QueryRequest{Name: &in.Name})
	if err != nil {
		return 0, err
	}
	if exists > 0 {
		return 0, errors.ErrConflict
	}
	m := in.ToUpstream()
	m.ApplyDefaults()
	if err := s.up.TxCreate(m, in.Nodes); err != nil {
		return 0, err
	}
	return m.Id, nil
}

// Update 编辑上游并重建节点列表（同一事务）。
func (s *Service) Update(id uint, in *upstreamdata.SaveInput) error {
	old, err := s.up.GetBy(&upstreamdata.QueryRequest{ID: &id})
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(in.Name)) == 0 {
		return errors.ErrInvalidInput
	}
	dup, err := s.up.Count(&upstreamdata.QueryRequest{Name: &in.Name})
	if err != nil {
		return err
	}
	if dup > 0 && old.Name != in.Name {
		return errors.ErrConflict
	}
	m := in.ToUpstream()
	m.ApplyDefaults()
	return s.up.TxUpdate(id, m, in.Nodes)
}

// Delete 删除上游（绑定、节点、上游同事务删除），返回解除的绑定数。
func (s *Service) Delete(id uint) (int64, error) {
	return s.up.TxDelete(id)
}
