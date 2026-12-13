// 反向代理校验与批量汇总：证书引用、上游引用、端点冲突、dial 汇总。
package proxy

import (
	"errors"
	"regexp"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// upstreamRequired 判断站点类型是否必须绑定上游组。
// 只有反向代理与子网站需要上游；静态网站走文件根目录，四层代理走独立转发目标。
func upstreamRequired(t proxydata.SiteType) bool {
	return t == proxydata.SiteTypeReverse || t == proxydata.SiteTypeSub
}

// checkUpstreamRef 校验上游绑定：反向代理/子网站必须绑定上游组，
// 且上游组至少有一个启用节点；静态网站与四层代理不使用上游。
func (s *Service) checkUpstreamRef(m *proxydata.ReverseProxy) error {
	needUpstream := upstreamRequired(m.Type)
	if strings.Compare(m.UpstreamUuid, ``) == 0 {
		if needUpstream {
			return berrors.New(berrors.CodeSiteUpstreamRequired, berrors.CodeSiteUpstreamRequired.Describe())
		}
		return nil
	}
	rows, _, err := s.up.List(&upstreamdata.QueryRequest{Uuids: []string{m.UpstreamUuid}, Size: -1})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return berrors.ErrUpstreamNotFound
	}
	if !needUpstream {
		return nil
	}
	details, err := s.upsvc.DialDetails([]string{m.UpstreamUuid})
	if err != nil {
		return err
	}
	if detail := details[m.UpstreamUuid]; detail == nil || len(detail.Dials) == 0 {
		return berrors.New(berrors.CodeSiteUpstreamNoNodes, berrors.CodeSiteUpstreamNoNodes.Describe())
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
	if len(m.Type) != 0 && !m.Type.Valid() {
		return berrors.ErrInvalidInput
	}
	if err := validateConfigFields(m); err != nil {
		return err
	}
	switch m.Type {
	case proxydata.SiteTypeStatic:
		if len(strings.TrimSpace(m.SiteDir)) == 0 {
			return berrors.ErrInvalidInput
		}
	case proxydata.SiteTypeTCP:
		if m.ProxyProtocol != enum.TCP && m.ProxyProtocol != enum.UDP {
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

// 站点字段会原样写进 Web 服务配置（nginx server_name / location / root /
// proxy_pass）。这些字段一旦带换行或配置分隔符就能注入任意指令（例如
// 注入 `root /` 绕过文件管理器白名单读取宿主机文件），因此在业务入口
// 统一拒绝，渲染层再兜一层。
var (
	// configUnsafeChars 配置语法符号与控制字符（含 CR/LF/TAB）。
	configUnsafeChars = []string{"\r", "\n", "\t", "\x00", ";", "{", "}", `"`, `'`, "#", "`"}
	// domainPattern 合法主机名：字母/数字开头结尾，中间允许字母数字与 ._-，
	// 允许 *. 通配前缀（与 nginx server_name 的常用写法对齐）。
	domainPattern = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
)

// validateConfigFields 校验会进入配置模板的站点字段。
func validateConfigFields(m *proxydata.ReverseProxy) error {
	if !validDomainList(m.Domain) {
		return berrors.ErrInvalidInput
	}
	for _, value := range []string{m.Name, m.Path, m.SiteDir, m.ProxyTarget, m.IndexFiles, m.AuthRealm} {
		if containsUnsafeConfigChars(value) {
			return berrors.ErrInvalidInput
		}
	}
	return nil
}

// validDomainList 域名允许逗号 / 空格分隔多个；空表示不绑定域名。
func validDomainList(raw string) bool {
	// 先按原始串拒绝控制字符：先切分再校验会让 `a.com\nroot /;` 这类
	// 「换行 + 注入」被拆成看似合法的两段而漏过。
	if containsUnsafeConfigChars(raw) {
		return false
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' '
	})
	for _, item := range fields {
		if !domainPattern.MatchString(item) {
			return false
		}
	}
	return true
}

// containsUnsafeConfigChars 判断字段是否含控制字符或配置语法符号。
func containsUnsafeConfigChars(value string) bool {
	for _, bad := range configUnsafeChars {
		if strings.Contains(value, bad) {
			return true
		}
	}
	return false
}
