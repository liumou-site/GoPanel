package configsync

import (
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	proxyrepo "cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	upstreamrepo "cnb.cool/liumou.site/GoPanel/internal/repository/upstream"
	upsvc "cnb.cool/liumou.site/GoPanel/internal/service/upstream"
	"cnb.cool/liumou.site/GoPanel/internal/store"

	"go.uber.org/zap"
	"gorm.io/gorm"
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
	// 说明（ISSUE #213 批次 6 结论）：本处保留 GORM 直用，属合理例外 ——
	// importSite 需要「站点 + 上游 + 节点 + 绑定」四表同一事务写入，
	// 不是「读 KV→写 KV」的重复模式，收敛到 repository/kv 无收益。
	// 事务边界由 store.WithTx 提供，与四层架构不冲突。
	proxy.ApplyDefaults()
	var upstream *upstreamdata.Upstream
	if len(site.Upstream) > 0 {
		upstream = &upstreamdata.Upstream{Name: site.Name, Protocol: `http`}
		upstream.ApplyDefaults()
	}
	err := store.WithTx(func(tx *gorm.DB) error {

		if err := tx.Create(proxy).Error; err != nil {
			return err
		}
		if upstream == nil {
			return nil
		}
		if err := tx.Create(upstream).Error; err != nil {
			return err
		}
		nodes := make([]upstreamdata.Node, 0, len(site.Upstream))
		for _, dial := range site.Upstream {
			nodes = append(nodes, upstreamdata.Node{
				Name:    dial,
				Address: dialAddressHost(dial),
				Port:    dialAddressPort(dial),
			})
		}
		if err := createNodes(tx, upstream.Id, nodes); err != nil {
			return err
		}
		return tx.Create(&proxydata.UpstreamBind{ProxyId: proxy.Id, UpstreamId: upstream.Id}).Error
	})
	if err != nil {
		return err
	}
	if upstream != nil {
		upstreamrepo.NewUpstream().UpdateStatus(upstream.Id, `online`, 0)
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
		dials, err := s.proxyDials(proxy.Id)
		if err != nil {
			return ``, err
		}
		return s.renderWithDials(proxy, dials, `caddy`)
	}
	return s.renderWithDials(proxy, nil, `caddy`)
}

// RenderPreview 按提交的站点字段与上游绑定渲染配置（未落库站点的预览用）。
// kind 为 nginx 时输出 nginx 配置，其余按 caddy 渲染。
func (s *ConfigSyncService) RenderPreview(proxy *proxydata.ReverseProxy, binds []proxydata.BindItem, kind string) (string, error) {
	return s.renderWithDials(proxy, s.dialsFromBinds(binds), kind)
}

// dialsFromBinds 从提交的上游绑定解析 dial 列表（预览渲染用，失败时返回空）
func (s *ConfigSyncService) dialsFromBinds(binds []proxydata.BindItem) []string {
	if len(binds) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(binds))
	for _, b := range binds {
		ids = append(ids, b.UpstreamId)
	}
	dialMap, err := upsvc.New().DialDetails(ids)
	if err != nil {
		return nil
	}
	dials := []string{}
	for _, b := range binds {
		if detail, ok := dialMap[b.UpstreamId]; ok {
			dials = append(dials, detail.Dials...)
		}
	}
	return dials
}

// renderWithDials 按服务类型与上游 dial 列表渲染站点配置（dials 供 reverse/sub 使用）。
func (s *ConfigSyncService) renderWithDials(proxy *proxydata.ReverseProxy, dials []string, kind string) (string, error) {
	if isNginxKind(kind) {
		switch proxy.Type {
		case proxydata.SiteTypeTCP:
			return s.renderNginxStream(proxy), nil
		case proxydata.SiteTypeStatic:
			return s.renderNginxStaticSite(proxy, kind), nil
		default:
			return s.renderNginxReverseSite(proxy, dials, kind), nil
		}
	}
	switch proxy.Type {
	case proxydata.SiteTypeStatic:
		return s.renderStatic(proxy, kind), nil
	case proxydata.SiteTypeTCP:
		return s.renderLayer4(proxy), nil
	default: // reverse / sub_site：子网站按「父域名 + 子路径」渲染，与反向代理共用 Caddy 站点块
		return s.renderReverseSite(proxy, dials, kind)
	}
}

// proxyExists 判断数据库中是否已存在同名代理
func (s *ConfigSyncService) proxyExists(name string) bool {
	if _, err := proxyrepo.New().GetBy(&proxydata.QueryRequest{Name: &name}); err == nil {
		return true
	}
	return false
}

// createNodes 在事务内批量写入上游节点。
func createNodes(tx *gorm.DB, upstreamID uint, nodes []upstreamdata.Node) error {
	for i := range nodes {
		nodes[i].UpstreamId = upstreamID
		if err := tx.Create(&nodes[i]).Error; err != nil {
			return err
		}
	}
	return nil
}
