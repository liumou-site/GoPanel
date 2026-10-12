package configsync

import (
	proxydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upstream"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	proxyrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/upstream"

	"go.uber.org/zap"
)

// importSite 将解析出的站点写入数据库（代理 + 上游组 + 节点），整体在一个事务内。
// 解析出的字段（端口/协议/路径/后端节点）全部落库，保证「导出 → 再导入」闭环。
func (s *ConfigSyncService) importSite(site ParsedSite) error {
	proxy := &proxydata.ReverseProxy{
		Name:       site.Name,
		Domain:     site.Domain,
		Path:       site.Path,
		Protocol:   `http`,
		ListenPort: listenPortOf(site.Listen),
	}
	proxy.ApplyDefaults()
	var upstream *upstreamdata.Upstream
	if len(site.Upstream) > 0 {
		upstream = &upstreamdata.Upstream{Name: site.Name, Protocol: `http`}
		upstream.ApplyDefaults()
	}
	nodes := make([]upstreamdata.Node, 0, len(site.Upstream))
	for _, dial := range site.Upstream {
		nodes = append(nodes, upstreamdata.Node{
			Name:    dial,
			Address: dialAddressHost(dial),
			Port:    dialAddressPort(dial),
		})
	}
	// 站点 + 上游 + 节点 + 绑定四表同一事务写入（数据访问收敛 repository/proxy）
	err := proxyrepo.New().TxCreateWithUpstream(proxy, upstream, nodes)
	if err != nil {
		return err
	}
	if upstream != nil {
		if err := upstreamrepo.NewUpstream().UpdateStatus(upstream.Uuid, `online`, 0); err != nil {
			logger.Warn(`更新上游状态失败`, zap.Error(err))
		}
	}
	logger.Info(`导入站点成功`,
		zap.String(`name`, site.Name), zap.String(`domain`, site.Domain),
		zap.Int(`listen_port`, proxy.ListenPort), zap.Int(`nodes`, len(site.Upstream)))
	return nil
}

// renderProxy 将数据库中的站点渲染为 Caddyfile 文本。
// 完整消费站点字段：类型（反向代理/静态网站/子网站/TCP-UDP 代理）、
// 域名（缺省回退监听端口）、监听端口、路径（handle_path）、协议、
// SSL 证书、负载均衡策略与启用状态。
func (s *ConfigSyncService) renderProxy(proxy *proxydata.ReverseProxy) (string, error) {
	// 反向代理 / 子网站需要上游 dial；静态网站与四层代理不绑定上游
	if proxy.Type == proxydata.SiteTypeReverse || proxy.Type == proxydata.SiteTypeSub {
		dials, err := s.proxyDials(proxy)
		if err != nil {
			return ``, err
		}
		return s.renderWithDials(proxy, dials, NewRenderTarget(`caddy`))
	}
	return s.renderWithDials(proxy, nil, NewRenderTarget(`caddy`))
}

// RenderPreview 按提交的站点字段渲染配置（未落库站点的预览用；
// 站点经 upstream_uuid 直挂单个上游组）。kind 为 nginx 时输出 nginx 配置，其余按 caddy 渲染。
func (s *ConfigSyncService) RenderPreview(proxy *proxydata.ReverseProxy, kind string) (string, error) {
	dials, err := s.proxyDials(proxy)
	if err != nil {
		return ``, err
	}
	return s.renderWithDials(proxy, dials, NewRenderTarget(kind))
}

// renderWithDials 按服务类型与上游 dial 列表渲染站点配置（dials 供 reverse/sub 使用）。
func (s *ConfigSyncService) renderWithDials(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) (string, error) {
	if isNginxKind(target.Kind) {
		return s.renderNginxWithDials(proxy, dials, target)
	}
	switch proxy.Type {
	case proxydata.SiteTypeStatic:
		return s.renderStatic(proxy, target.Kind), nil
	case proxydata.SiteTypeTCP:
		return s.renderLayer4(proxy), nil
	default: // reverse / sub_site：子网站按「父域名 + 子路径」渲染，与反向代理共用 Caddy 站点块
		return s.renderReverseSite(proxy, dials, target.Kind)
	}
}

// proxyExists 判断数据库中是否已存在同名代理
func (s *ConfigSyncService) proxyExists(name string) bool {
	if _, err := proxyrepo.New().GetBy(&proxydata.QueryRequest{Name: &name}); err == nil {
		return true
	}
	return false
}
