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

// ParseBinds 解析前端提交的绑定 JSON。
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

// checkCertRef 校验引用的托管证书是否存在（空表示不引用）。
func (s *Service) checkCertRef(m *proxydata.ReverseProxy) error {
	if m.SslCertUuid == `` {
		return nil
	}
	_, err := s.cert.GetBy(&certificatedata.QueryRequest{Uuid: m.SslCertUuid})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return berrors.ErrInvalidInput
		}
		return err
	}
	return nil
}

// certNames 批量取证书名称（uuid → name）。
func (s *Service) certNames(uuids []string) map[string]string {
	result := map[string]string{}
	rows, err := s.cert.ListAll()
	if err != nil {
		return result
	}
	want := make(map[string]bool, len(uuids))
	for _, u := range uuids {
		if u != `` {
			want[u] = true
		}
	}
	for _, row := range rows {
		if want[row.Uuid] {
			result[row.Uuid] = row.Name
		}
	}
	return result
}

// checkEndpointConflict 校验「名称」与「域名 + 监听端口 + 路径」不可重复。
// excludeUuid 为编辑场景下需排除的自身标识。
func (s *Service) checkEndpointConflict(m *proxydata.ReverseProxy, excludeUuid string) error {
	key := m.ProxyEndpointKey()
	nameKey := strings.TrimSpace(m.Name)
	rows, err := s.repo.ListAll()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Uuid == excludeUuid {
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

// dialsByProxyUuids 批量汇总多个代理关联的上游 dial（一次绑定查询 + 一次节点查询）。
func (s *Service) dialsByProxyUuids(proxyUuids []string) (map[string]string, error) {
	result := map[string]string{}
	bindMap, err := s.bind.ListByProxyUuids(proxyUuids)
	if err != nil {
		return result, err
	}
	upstreamUuids := make([]string, 0, len(proxyUuids))
	seen := map[string]bool{}
	for _, binds := range bindMap {
		for _, b := range binds {
			if seen[b.UpstreamUuid] {
				continue
			}
			seen[b.UpstreamUuid] = true
			upstreamUuids = append(upstreamUuids, b.UpstreamUuid)
		}
	}
	dials, err := s.upsvc.DialDetails(upstreamUuids)
	if err != nil {
		return result, err
	}
	for _, proxyUuid := range proxyUuids {
		all := []string{}
		for _, b := range bindMap[proxyUuid] {
			if detail, ok := dials[b.UpstreamUuid]; ok {
				all = append(all, detail.Dials...)
			}
		}
		result[proxyUuid] = util.JoinDials(all)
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
