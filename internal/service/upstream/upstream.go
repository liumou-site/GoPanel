// Package upstream 上游资产业务编排（不含 HTTP 语义）。
//
// 迁移自 backend/service/upstream_service.go：
// 事务经 repository Tx 聚合方法，节点与 dial 逻辑见同包 node.go / dial.go。
package upstream

import (
	"strings"
	"sync"
	"sync/atomic"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	"cnb.cool/liumou178/GoPanel/internal/errors"
	upstreamrepo "cnb.cool/liumou178/GoPanel/internal/repository/upstream"
	"cnb.cool/liumou178/GoPanel/internal/util"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ListItem 列表项：上游基本信息 + 节点数与 dial 汇总。
type ListItem struct {
	upstreamdata.Upstream        // 内嵌上游基础字段
	NodeCount             int    `json:"node_count"` // 后端节点数量
	Dial                  string `json:"dial"`       // dial 地址汇总
}

// WithNodes 上游及其绑定的后端节点（含各绑定的权重/备用配置）。
type WithNodes struct {
	upstreamdata.Upstream                         // 内嵌上游基础字段
	Dial                  string                  `json:"dial"`  // dial 地址汇总
	Nodes                 []upstreamdata.NodeView `json:"nodes"` // 绑定的后端节点（含绑定配置）
}

// Service 上游资产服务。
type Service struct {
	up   *upstreamrepo.UpstreamRepo // 上游主表仓储
	node *upstreamrepo.NodeRepo     // 节点资源仓储
	bind *upstreamrepo.NodeBindRepo // 上游↔节点绑定仓储

	healthOnce sync.Once      // 后台巡检启动守卫（仅启动一次）
	sweepOnce  *atomic.Bool   // 巡检进行中标记（上一轮未结束则跳过本轮）
	asyncWg    sync.WaitGroup // 异步探活 goroutine 计数（见 WaitAsync）
}

// New 创建上游服务。
func New() *Service {
	return &Service{up: upstreamrepo.NewUpstream(), node: upstreamrepo.NewNode(),
		bind: upstreamrepo.NewNodeBind()}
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
	uuids := make([]string, 0, len(rows))
	for _, row := range rows {
		uuids = append(uuids, row.Uuid)
	}
	dialMap, err := s.DialDetails(uuids)
	if err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		detail := dialMap[row.Uuid]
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
	uuids := make([]string, 0, len(rows))
	for _, row := range rows {
		uuids = append(uuids, row.Uuid)
	}
	dialMap, err := s.DialDetails(uuids)
	if err != nil {
		return nil, err
	}
	result := make([]WithNodes, 0, len(rows))
	for _, row := range rows {
		detail := dialMap[row.Uuid]
		item := WithNodes{Upstream: *row}
		if detail != nil {
			item.Dial = util.JoinDials(detail.Dials)
		}
		result = append(result, item)
	}
	return result, nil
}

// Get 查询单个上游（含绑定节点视图与 dial 汇总）。
func (s *Service) Get(uuid string) (*WithNodes, error) {
	up, err := s.up.GetBy(&upstreamdata.QueryRequest{Uuid: uuid})
	if err != nil {
		return nil, err
	}
	nodes, err := s.nodeViews(uuid)
	if err != nil {
		return nil, err
	}
	dials := make([]string, 0, len(nodes))
	for i := range nodes {
		if dial := nodes[i].Dial(); strings.Compare(dial, ``) != 0 {
			dials = append(dials, dial)
		}
	}
	return &WithNodes{Upstream: *up, Nodes: nodes, Dial: util.JoinDials(dials)}, nil
}

// Create 新增上游（名称唯一性校验）并写入节点绑定，同一事务完成；返回新上游 UUID。
func (s *Service) Create(in *upstreamdata.SaveInput) (string, error) {
	if len(strings.TrimSpace(in.Name)) == 0 {
		return ``, errors.ErrInvalidInput
	}
	if err := normalizeLoadBalance(in); err != nil {
		return ``, err
	}
	binds, err := s.resolveBindings(in.Bindings)
	if err != nil {
		return ``, err
	}
	exists, err := s.up.Count(&upstreamdata.QueryRequest{Name: &in.Name})
	if err != nil {
		return ``, err
	}
	if exists > 0 {
		return ``, errors.ErrConflict
	}
	m := in.ToUpstream()
	m.ApplyDefaults()
	if err := s.up.TxCreate(m, binds); err != nil {
		return ``, err
	}
	return m.Uuid, nil
}

// Update 编辑上游并重建节点绑定列表（同一事务）。
func (s *Service) Update(uuid string, in *upstreamdata.SaveInput) error {
	old, err := s.up.GetBy(&upstreamdata.QueryRequest{Uuid: uuid})
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(in.Name)) == 0 {
		return errors.ErrInvalidInput
	}
	if err := normalizeLoadBalance(in); err != nil {
		return err
	}
	binds, err := s.resolveBindings(in.Bindings)
	if err != nil {
		return err
	}
	dup, err := s.up.Count(&upstreamdata.QueryRequest{Name: &in.Name})
	if err != nil {
		return err
	}
	if dup > 0 && strings.Compare(old.Name, in.Name) != 0 {
		return errors.ErrConflict
	}
	m := in.ToUpstream()
	m.ApplyDefaults()
	return s.up.TxUpdate(uuid, m, binds)
}

// Delete 删除上游（代理绑定、节点绑定、上游同事务删除），返回解除的代理绑定数。
// 绑定的节点是全局资源，不随上游删除。
func (s *Service) Delete(uuid string) (int64, error) {
	return s.up.TxDelete(uuid)
}

// normalizeLoadBalance 归一化并校验上游组负载均衡策略：空取轮询，非法值拒绝。
func normalizeLoadBalance(in *upstreamdata.SaveInput) error {
	in.LoadBalance = in.LoadBalance.Normalize()
	if !in.LoadBalance.Valid() {
		logger.Warn(`上游负载均衡校验失败`, zap.String(`load_balance`, string(in.LoadBalance)))
		return errors.ErrInvalidInput
	}
	return nil
}

// resolveBindings 校验并展开节点绑定提交：节点必填且存在、不可重复，
// 返回带默认值的落库绑定列表（细节原因记日志，对外返回哨兵错误）。
func (s *Service) resolveBindings(in []upstreamdata.NodeBindInput) ([]upstreamdata.NodeBind, error) {
	if len(in) == 0 {
		logger.Warn(`上游节点绑定校验失败`, zap.String(`reason`, `至少绑定一个后端节点`))
		return nil, errors.ErrInvalidInput
	}
	seen := map[string]bool{}
	uuids := make([]string, 0, len(in))
	for _, item := range in {
		if strings.Compare(item.NodeUuid, ``) == 0 || seen[item.NodeUuid] {
			logger.Warn(`上游节点绑定校验失败`, zap.String(`node_uuid`, item.NodeUuid), zap.String(`reason`, `绑定无效或重复`))
			return nil, errors.ErrInvalidInput
		}
		seen[item.NodeUuid] = true
		uuids = append(uuids, item.NodeUuid)
	}
	nodes, err := s.node.ListByUuids(uuids)
	if err != nil {
		return nil, err
	}
	binds := make([]upstreamdata.NodeBind, 0, len(in))
	for _, item := range in {
		if _, ok := nodes[item.NodeUuid]; !ok {
			logger.Warn(`上游节点绑定校验失败`, zap.String(`node_uuid`, item.NodeUuid), zap.String(`reason`, `节点不存在`))
			return nil, errors.ErrInvalidInput
		}
		binds = append(binds, upstreamdata.NodeBind{
			NodeUuid: item.NodeUuid, Weight: item.Weight, Backup: enum.Switch(item.Backup),
		})
	}
	return binds, nil
}
