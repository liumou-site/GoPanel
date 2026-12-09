// 反向代理校验与批量汇总：证书引用、上游引用、端点冲突、dial 汇总。
package proxy

import (
	"errors"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// checkUpstreamRef 校验绑定的上游组存在（空表示未绑定，转发回退本机端口）。
func (s *Service) checkUpstreamRef(m *proxydata.ReverseProxy) error {
	if strings.Compare(m.UpstreamUuid, ``) == 0 {
		return nil
	}
	rows, _, err := s.up.List(&upstreamdata.QueryRequest{Uuids: []string{m.UpstreamUuid}, Size: -1})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return berrors.ErrUpstreamNotFound
	}
	return nil
}

// checkCertRef 校验引用的托管证书是否存在（空表示不引用）。
func (s *Service) checkCertRef(m *proxydata.ReverseProxy) error {
	if strings.Compare(m.SslCertUuid, ``) == 0 {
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
		if strings.Compare(u, ``) != 0 {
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
		if strings.Compare(row.Uuid, excludeUuid) == 0 {
			continue
		}
		if strings.Compare(strings.TrimSpace(row.Name), nameKey) == 0 {
			return berrors.ErrConflict
		}
		if strings.Compare(row.ProxyEndpointKey(), key) == 0 {
			return berrors.ErrDomainConflict
		}
	}
	return nil
}

// dialsByProxyUuids 批量汇总多个代理绑定上游的 dial（一次站点查询 + 一次批量 dial）。
// 单上游模型：站点行自带 upstream_uuid，聚合时按上游 UUID 去重查询。
func (s *Service) dialsByProxyUuids(proxyUuids []string) (map[string]string, error) {
	result := map[string]string{}
	proxies, err := s.repo.ListByUuids(proxyUuids)
	if err != nil {
		return result, err
	}
	upstreamUuids := make([]string, 0, len(proxyUuids))
	seen := map[string]bool{}
	for _, p := range proxies {
		if strings.Compare(p.UpstreamUuid, ``) != 0 && !seen[p.UpstreamUuid] {
			seen[p.UpstreamUuid] = true
			upstreamUuids = append(upstreamUuids, p.UpstreamUuid)
		}
	}
	dials, err := s.upsvc.DialDetails(upstreamUuids)
	if err != nil {
		return result, err
	}
	for _, proxyUuid := range proxyUuids {
		all := []string{}
		if p := proxies[proxyUuid]; p != nil {
			if detail, ok := dials[p.UpstreamUuid]; ok {
				all = append(all, detail.Dials...)
			}
		}
		result[proxyUuid] = util.JoinDials(all)
	}
	return result, nil
}

// validateSite 按网站类型校验必填字段。
func validateSite(m *proxydata.ReverseProxy) error {
	if strings.Compare(m.Type, ``) != 0 && !proxydata.ValidSiteType(m.Type) {
		return berrors.ErrInvalidInput
	}
	switch m.Type {
	case proxydata.SiteTypeStatic:
		if len(strings.TrimSpace(m.SiteDir)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeTCP:
		if strings.Compare(m.ProxyProtocol, `tcp`) != 0 && strings.Compare(m.ProxyProtocol, `udp`) != 0 {
			return berrors.ErrInvalidInput
		}
		if len(strings.TrimSpace(m.ProxyTarget)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeSub:
		if strings.Compare(m.PathPrefix(), `/`) == 0 {
			return berrors.ErrInvalidInput
		}
	}
	return nil
}
