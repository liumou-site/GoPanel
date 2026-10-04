// 后端节点资源业务逻辑（全局基础资产）。
//
// 节点仅描述转发目标与探活状态；创建/编辑做名称唯一与地址校验，
// 删除前检查绑定占用（被上游绑定的节点不允许删除）。
package upstream

import (
	"errors"
	"strings"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Nodes 分页查询后端节点资源。
func (s *Service) Nodes(req *upstreamdata.NodeQueryRequest) ([]*upstreamdata.Node, int64, error) {
	return s.node.List(req)
}

// NodeCreate 新增后端节点资源（名称唯一、地址必填），返回新节点 ID。
func (s *Service) NodeCreate(in *upstreamdata.NodeInput) (uint, error) {
	if err := validateNodeInput(in); err != nil {
		return 0, err
	}
	if err := s.checkNodeNameUnique(in.Name, 0); err != nil {
		return 0, err
	}
	m := &upstreamdata.Node{
		Name: in.Name, Address: in.Address, Port: in.Port,
		Remark: in.Remark, AppIdent: in.AppIdent, Status: in.Status,
	}
	m.ApplyDefaults()
	if err := s.node.Create(m); err != nil {
		return 0, err
	}
	return m.Id, nil
}

// NodeUpdate 编辑后端节点资源（名称唯一性排除自身）。
func (s *Service) NodeUpdate(id uint, in *upstreamdata.NodeInput) error {
	if _, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{ID: &id}); err != nil {
		return err
	}
	if err := validateNodeInput(in); err != nil {
		return err
	}
	if err := s.checkNodeNameUnique(in.Name, id); err != nil {
		return err
	}
	m := &upstreamdata.Node{
		Id: id, Name: in.Name, Address: in.Address, Port: in.Port,
		Remark: in.Remark, AppIdent: in.AppIdent, Status: in.Status,
	}
	return s.node.Update(m)
}

// NodeDelete 删除后端节点资源；被上游绑定的节点拒绝删除（防止上游配置被静默改写）。
func (s *Service) NodeDelete(id uint) error {
	if _, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{ID: &id}); err != nil {
		return err
	}
	counts, err := s.bind.CountByNodeIds([]uint{id})
	if err != nil {
		return err
	}
	if n := counts[id]; n > 0 {
		logger.Warn(`后端节点删除被拒绝（存在上游绑定）`,
			zap.Uint(`node_id`, id), zap.Int64(`upstreams`, n))
		return berrors.ErrConflict
	}
	return s.node.Delete(&upstreamdata.NodeQueryRequest{ID: &id})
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

// EnsureNode 按名称幂等获取或创建节点资源（商店安装/导入链路用）：
// 名称已存在时直接复用；否则按地址+端口复用同后端的既有节点，无匹配才新建。
// status 为新建节点的初始状态（空取默认 enabled）。返回节点 ID 与是否本次新建。
func (s *Service) EnsureNode(name, address string, port int, appIdent, remark, status string) (uint, bool, error) {
	if existing, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &name}); err == nil {
		return existing.Id, false, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return 0, false, err
	}
	if existing, err := s.node.GetByAddressPort(address, port); err == nil {
		return existing.Id, false, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return 0, false, err
	}
	in := &upstreamdata.NodeInput{
		Name: name, Address: address, Port: port,
		AppIdent: appIdent, Remark: remark, Status: status,
	}
	id, err := s.NodeCreate(in)
	if err != nil {
		return 0, false, err
	}
	logger.Info(`后端节点资源已创建`,
		zap.String(`name`, name), zap.String(`address`, address), zap.Int(`port`, port),
		zap.String(`app_ident`, appIdent))
	return id, true, nil
}

// checkNodeNameUnique 名称唯一性校验（excludeId 为编辑时排除自身）。
func (s *Service) checkNodeNameUnique(name string, excludeId uint) error {
	existing, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &name})
	if err != nil {
		if err == berrors.ErrNotFound {
			return nil
		}
		return err
	}
	if existing.Id != excludeId {
		return berrors.ErrConflict
	}
	return nil
}

// validateNodeInput 节点入参校验（名称/地址必填，端口范围）。
func validateNodeInput(in *upstreamdata.NodeInput) error {
	if strings.TrimSpace(in.Name) == `` {
		return berrors.ErrInvalidInput
	}
	if strings.TrimSpace(in.Address) == `` {
		return berrors.ErrInvalidInput
	}
	if in.Port < 0 || in.Port > 65535 {
		return berrors.ErrInvalidInput
	}
	return nil
}
