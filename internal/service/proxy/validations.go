// 反向代理校验与批量汇总：证书引用、端点冲突、dial 汇总。
package proxy

import (
	"encoding/json"
	"errors"
	"strings"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/util"
)

// ParseBinds 解析前端提交的绑定 JSON（与既有 API 契约兼容）。
func ParseBinds(raw string) ([]proxydata.BindItem, error) {
	if len(strings.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var items []proxydata.BindItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// checkCertRef 校验引用的托管证书是否存在（0 表示不引用）。
func (s *Service) checkCertRef(m *proxydata.ReverseProxy) error {
	if m.SslCertId == 0 {
		return nil
	}
	_, err := s.cert.GetBy(&certificatedata.QueryRequest{ID: &m.SslCertId})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return berrors.ErrInvalidInput
		}
		return err
	}
	return nil
}

// certNames 批量取证书名称（id → name）。
func (s *Service) certNames(ids []uint) map[uint]string {
	result := map[uint]string{}
	rows, err := s.cert.ListAll()
	if err != nil {
		return result
	}
	want := make(map[uint]bool, len(ids))
	for _, id := range ids {
		if id > 0 {
			want[id] = true
		}
	}
	for _, row := range rows {
		if want[row.Id] {
			result[row.Id] = row.Name
		}
	}
	return result
}

// checkEndpointConflict 校验「名称」与「域名 + 监听端口 + 路径」不可重复。
// excludeID 为编辑场景下需排除的自身主键。
func (s *Service) checkEndpointConflict(m *proxydata.ReverseProxy, excludeID uint) error {
	key := m.ProxyEndpointKey()
	nameKey := strings.TrimSpace(m.Name)
	rows, err := s.repo.ListAll()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Id == excludeID {
			continue
		}
		if strings.TrimSpace(row.Name) == nameKey {
			return berrors.ErrConflict
		}
		if row.ProxyEndpointKey() == key {
			return berrors.ErrDomainConflict
		}
	}
	return nil
}

// dialsByProxyIDs 批量汇总多个代理关联的上游 dial（一次绑定查询 + 一次节点查询）。
func (s *Service) dialsByProxyIDs(proxyIDs []uint) (map[uint]string, error) {
	result := map[uint]string{}
	bindMap, err := s.bind.ListByProxyIds(proxyIDs)
	if err != nil {
		return result, err
	}
	upstreamIDs := make([]uint, 0, len(proxyIDs))
	seen := map[uint]bool{}
	for _, binds := range bindMap {
		for _, b := range binds {
			if seen[b.UpstreamId] {
				continue
			}
			seen[b.UpstreamId] = true
			upstreamIDs = append(upstreamIDs, b.UpstreamId)
		}
	}
	dials, err := s.upsvc.DialDetails(upstreamIDs)
	if err != nil {
		return result, err
	}
	for _, proxyID := range proxyIDs {
		all := []string{}
		for _, b := range bindMap[proxyID] {
			if detail, ok := dials[b.UpstreamId]; ok {
				all = append(all, detail.Dials...)
			}
		}
		result[proxyID] = util.JoinDials(all)
	}
	return result, nil
}

// validateSite 按网站类型校验必填字段。
func validateSite(m *proxydata.ReverseProxy) error {
	if m.Type != `` && !proxydata.ValidSiteType(m.Type) {
		return berrors.ErrInvalidInput
	}
	switch m.Type {
	case proxydata.SiteTypeStatic:
		if len(strings.TrimSpace(m.SiteDir)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeTCP:
		if m.ProxyProtocol != `tcp` && m.ProxyProtocol != `udp` {
			return berrors.ErrInvalidInput
		}
		if len(strings.TrimSpace(m.ProxyTarget)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeSub:
		if m.PathPrefix() == `/` {
			return berrors.ErrInvalidInput
		}
	}
	return nil
}
