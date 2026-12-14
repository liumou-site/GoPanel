// 后端节点资源业务逻辑（全局基础资产）。
//
// 节点仅描述转发目标与探活状态；创建/编辑做名称唯一与地址校验，
// 删除前检查绑定占用（被上游绑定的节点不允许删除）。
package upstream

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Nodes 分页查询后端节点资源。
func (s *Service) Nodes(req *upstreamdata.NodeQueryRequest) ([]*upstreamdata.Node, int64, error) {
	return s.node.List(req)
}

// NodeCreate 新增后端节点资源（名称唯一、地址必填），返回新节点 UUID。
func (s *Service) NodeCreate(in *upstreamdata.NodeInput) (string, error) {
	if err := validateNodeInput(in); err != nil {
		return ``, err
	}
	if err := s.checkNodeNameUnique(in.Name, ``); err != nil {
		return ``, err
	}
	m := &upstreamdata.Node{
		Name: in.Name, Protocol: in.Protocol, Address: in.Address, Port: in.Port,
		Remark: in.Remark, AppIdent: in.AppIdent, Status: in.Status,
	}
	m.ApplyDefaults()
	if err := s.node.Create(m); err != nil {
		return ``, err
	}
	// 创建后立即异步探活并落库（不等 60s 后台巡检）；来源用于链路日志关联
	source := `手动新增`
	if strings.Compare(in.AppIdent, ``) != 0 {
		source = `应用 ` + in.AppIdent
	}
	s.CheckNodeAsync(m.Uuid, source)
	return m.Uuid, nil
}

// NodeUpdate 编辑后端节点资源（名称唯一性排除自身）。
func (s *Service) NodeUpdate(uuid string, in *upstreamdata.NodeInput) error {
	old, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Uuid: uuid})
	if err != nil {
		return err
	}
	if err := validateNodeInput(in); err != nil {
		return err
	}
	if err := s.checkNodeNameUnique(in.Name, uuid); err != nil {
		return err
	}
	m := &upstreamdata.Node{
		Id: old.Id, Uuid: uuid, Name: in.Name, Protocol: in.Protocol, Address: in.Address, Port: in.Port,
		Remark: in.Remark, AppIdent: in.AppIdent, Status: in.Status,
	}
	return s.node.Update(m)
}

// NodeDelete 删除后端节点资源；被上游绑定的节点拒绝删除（防止上游配置被静默改写）。
func (s *Service) NodeDelete(uuid string) error {
	if _, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Uuid: uuid}); err != nil {
		return err
	}
	counts, err := s.bind.CountByNodeUuids([]string{uuid})
	if err != nil {
		return err
	}
	if n := counts[uuid]; n > 0 {
		logger.Warn(`后端节点删除被拒绝（存在上游绑定）`,
			zap.String(`node_uuid`, uuid), zap.Int64(`upstreams`, n))
		return berrors.ErrConflict
	}
	return s.node.Delete(&upstreamdata.NodeQueryRequest{Uuid: uuid})
}

// NodeCountByName 按名称统计节点是否存在（自动创建幂等判断用）。
func (s *Service) NodeCountByName(name string) (bool, error) {
	_, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &name})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// FindNode 按名称或地址+端口查找已有后端节点 UUID，未找到返回空串。
// 与 EnsureNode 的区别：只查不建，供「只创建上游」时复用已存在的节点资产。
func (s *Service) FindNode(name, address string, port int) (string, error) {
	if existing, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &name}); err == nil {
		return existing.Uuid, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return ``, err
	}
	if existing, err := s.node.GetByAddressPort(address, port); err == nil {
		return existing.Uuid, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return ``, err
	}
	return ``, nil
}

// EnsureNode 按名称幂等获取或创建节点资源（商店安装/导入链路用）：
// 名称已存在时直接复用；否则按地址+端口复用同后端的既有节点，无匹配才新建。
// status 为新建节点的初始状态（空取默认 enabled）。返回节点 UUID 与是否本次新建。
func (s *Service) EnsureNode(p *upstreamdata.EnsureNodeParams) (string, bool, error) {
	if existing, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &p.Name}); err == nil {
		return existing.Uuid, false, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return ``, false, err
	}
	if existing, err := s.node.GetByAddressPort(p.Address, p.Port); err == nil {
		return existing.Uuid, false, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return ``, false, err
	}
	in := &upstreamdata.NodeInput{
		Name: p.Name, Protocol: p.Protocol, Address: p.Address, Port: p.Port,
		AppIdent: p.AppIdent, Remark: p.Remark, Status: enum.Status(p.Status),
	}
	uuid, err := s.NodeCreate(in)
	if err != nil {
		return ``, false, err
	}
	logger.Info(`后端节点资源已创建`,
		zap.String(`name`, p.Name), zap.String(`address`, p.Address), zap.Int(`port`, p.Port),
		zap.String(`app_ident`, p.AppIdent))
	return uuid, true, nil
}

// checkNodeNameUnique 名称唯一性校验（excludeUuid 为编辑时排除自身）。
func (s *Service) checkNodeNameUnique(name, excludeUuid string) error {
	existing, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &name})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil
		}
		return err
	}
	if strings.Compare(existing.Uuid, excludeUuid) != 0 {
		return berrors.ErrConflict
	}
	return nil
}

// validateNodeInput 节点入参校验（名称/地址必填，端口范围）。
func validateNodeInput(in *upstreamdata.NodeInput) error {
	in.Protocol = in.Protocol.Normalize()
	if !in.Protocol.Valid() {
		return berrors.ErrInvalidInput
	}
	if strings.Compare(strings.TrimSpace(in.Name), ``) == 0 {
		return berrors.ErrInvalidInput
	}
	if strings.Compare(strings.TrimSpace(in.Address), ``) == 0 {
		return berrors.ErrInvalidInput
	}
	if in.Port < 0 || in.Port > 65535 {
		return berrors.ErrInvalidInput
	}
	return nil
}
