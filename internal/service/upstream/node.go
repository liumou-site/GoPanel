// 上游节点业务逻辑与节点 JSON 解析。
package upstream

import (
	"encoding/json"
	"strings"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	"cnb.cool/liumou.site/GoPanel/internal/errors"
)

// Nodes 分页查询上游节点。
func (s *Service) Nodes(req *upstreamdata.NodeQueryRequest) ([]*upstreamdata.Node, int64, error) {
	return s.node.List(req)
}

// NodeCreate 为指定上游新增后端节点。
func (s *Service) NodeCreate(node *upstreamdata.Node) error {
	if _, err := s.up.GetBy(&upstreamdata.QueryRequest{ID: &node.UpstreamId}); err != nil {
		return err
	}
	if len(strings.TrimSpace(node.Address)) == 0 {
		return errors.ErrInvalidInput
	}
	node.ApplyDefaults()
	return s.node.Create(node)
}

// NodeUpdate 编辑后端节点。
func (s *Service) NodeUpdate(id uint, node *upstreamdata.Node) error {
	old, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{ID: &id})
	if err != nil {
		return err
	}
	node.Id = id
	node.UpstreamId = old.UpstreamId
	return s.node.Update(node)
}

// NodeDelete 删除后端节点。
func (s *Service) NodeDelete(id uint) error {
	_, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{ID: &id})
	if err != nil {
		return err
	}
	return s.node.Delete(&upstreamdata.NodeQueryRequest{ID: &id})
}

// ParseNodes 解析前端提交的节点 JSON。
func ParseNodes(raw string) ([]upstreamdata.Node, error) {
	if len(strings.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var nodes []upstreamdata.Node
	if err := json.Unmarshal([]byte(raw), &nodes); err != nil {
		return nil, err
	}
	return nodes, nil
}
