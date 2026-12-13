// config_sync_render.go Caddy 站点渲染细节（reverse / static / layer4 / tls）。
package configsync

import (
	"fmt"
	"net"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webengine"
)

// renderReverseSite 渲染 Caddy HTTP 站点块（反向代理 / 子网站）。
func (s *ConfigSyncService) renderReverseSite(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) (string, error) {
	adv, err := webengine.Parse(proxy.AdvancedConfig)
	if err != nil {
		return ``, err
	}
	domain := caddySiteAddress(proxy, target)
	var sb strings.Builder
	// 状态标记：导出文件自带 status 指纹，导入/导出可据此识别"仅状态变更"的文件
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString(domain + " {\n")
	if proxy.SslEnabled.IsOn() || proxy.Protocol == proxydata.SiteProtocolHTTPS {
		tls, err := s.tlsLine(proxy, target, adv)
		if err != nil {
			return ``, err
		}
		sb.WriteString(tls)
	}
	sb.WriteString(caddyAdvancedLines(adv, webengine.Suffix(proxy.Uuid, proxy.Name)))
	// 无上游后端（站点尚未绑定上游）时回退本机端口，保证 reverse_proxy 参数完整；
	// Caddyfile 的 reverse_proxy 不接受空参数列表，否则整份配置加载失败
	// （nginx 渲染同口径回退 127.0.0.1:<端口>，两侧行为保持一致）。
	dialList := strings.Join(reverseDialsOrFallback(proxy, dials), " ")
	if strings.Compare(proxy.PathPrefix(), `/`) != 0 {
		// 注意：Caddyfile 的 handle_path 参数本身即带通配（/api*），不要再补 *
		fmt.Fprintf(&sb, "\thandle_path %s {\n", proxy.PathPrefix())
		sb.WriteString(caddyReverseProxy(dialList, proxy.LoadBalance, adv, "\t\t"))
		sb.WriteString("\t}\n")
	} else {
		sb.WriteString(caddyReverseProxy(dialList, proxy.LoadBalance, adv, "\t"))
	}
	sb.WriteString(s.renderCaddyAuthLines(proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String(), nil
}

// caddySiteAddress 渲染 Caddy 站点地址。
//
// Caddy 镜像固定监听容器内 80 / 443，宿主端口由 compose 的 ports 映射
// （例如 18082:80 / 18442:443）。把宿主端口写进站点块，Caddy 会在容器内
// 监听一个没发布的端口，站点从宿主机访问一律不通 —— 因此 docker 目标统一
// 按容器内端口渲染：纯 HTTP 站点带 http:// 前缀（:80），启用 SSL 的站点
// 不带前缀（:443 自动 HTTPS）。用户显式在域名里写了端口时以用户为准。
func caddySiteAddress(proxy *proxydata.ReverseProxy, target RenderTarget) string {
	domain := proxy.DisplayDomain()
	if target.RunMode != servicemgrdata.ModeDocker {
		return domain
	}
	https := proxy.SslEnabled.IsOn() || proxy.Protocol == proxydata.SiteProtocolHTTPS
	host := strings.TrimSpace(proxy.Domain)
	if strings.Compare(host, ``) == 0 {
		if https {
			return `:443`
		}
		return `:80`
	}
	if caddyHostHasPort(host) {
		return domain // 用户显式指定端口：按填写生效
	}
	if https {
		return host
	}
	return `http://` + host
}

// caddyHostHasPort 判断站点域名是否已显式带端口（IPv6 形如 [::1]:8080）。
func caddyHostHasPort(host string) bool {
	_, _, err := net.SplitHostPort(strings.TrimSpace(host))
	return err == nil
}

// renderStatic 渲染静态网站（root + file_server）。docker 目标的 root 必须写
// 容器内逻辑路径，否则 Caddy 在容器里读不到宿主机上的站点目录。
func (s *ConfigSyncService) renderStatic(proxy *proxydata.ReverseProxy, target RenderTarget) (string, error) {
	adv, err := webengine.Parse(proxy.AdvancedConfig)
	if err != nil {
		return ``, err
	}
	domain := caddySiteAddress(proxy, target)
	var sb strings.Builder
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString(domain + " {\n")
	if proxy.SslEnabled.IsOn() || proxy.Protocol == proxydata.SiteProtocolHTTPS {
		tls, err := s.tlsLine(proxy, target, adv)
		if err != nil {
			return ``, err
		}
		sb.WriteString(tls)
	}
	sb.WriteString(caddyAdvancedLines(adv, webengine.Suffix(proxy.Uuid, proxy.Name)))
	root := strings.TrimSpace(proxy.SiteDir)
	if strings.Compare(root, ``) == 0 {
		root = `/www/wwwroot/` + proxy.Name
	}
	siteRoot, err := target.SiteRoot(root)
	if err != nil {
		return ``, err
	}
	fmt.Fprintf(&sb, "\troot * %s\n", quoteCaddyToken(siteRoot))
	// 默认文档：file_server 原生按 index.html/index.htm 顺序查找；
	// 面板自定义默认文档（逗号分隔）转换为 try_files 保证顺序；
	// SPA 回退启用时在末尾追加 /index.html（找不到文件时回退单页入口）。
	tryTargets := []string{}
	if idx := strings.TrimSpace(proxy.IndexFiles); len(idx) != 0 {
		fields := strings.FieldsFunc(idx, func(r rune) bool { return r == ',' || r == ' ' })
		for _, f := range fields {
			if len(f) != 0 {
				tryTargets = append(tryTargets, f)
			}
		}
	}
	if adv.RewriteActive() && adv.Rewrite.SPA {
		tryTargets = append(tryTargets, `/index.html`)
	}
	if len(tryTargets) > 0 {
		fmt.Fprintf(&sb, "\ttry_files {path} %s\n", strings.Join(tryTargets, ` `))
	}
	sb.WriteString(s.renderCaddyAuthLines(proxy, "\t"))
	sb.WriteString("\tfile_server\n")
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String(), nil
}

// renderLayer4 渲染四层代理（TCP/UDP）。
//
// 依赖 Caddy 的 layer4 模块（https://github.com/mholt/caddy-l4）：
// 部署镜像需编译含 layer4 的 Caddy，否则该站点配置无法加载。
func (s *ConfigSyncService) renderLayer4(proxy *proxydata.ReverseProxy) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	// 端口与后端目标缺失时回退占位值：":0" 与空 proxy 都会让 Caddy 直接拒绝
	// 加载整份配置。占位配置可加载但不会真正转发，用户补齐字段后即生效
	// （与 nginx stream 渲染的空值兜底同口径）。
	listen := proxy.ListenPort
	if listen <= 0 {
		listen = 1
	}
	target := strings.TrimSpace(proxy.ProxyTarget)
	if strings.Compare(target, ``) == 0 {
		target = `127.0.0.1:1`
	}
	proto := proxy.ProxyProtocol
	if len(proto) == 0 {
		proto = enum.TCP
	}
	fmt.Fprintf(&sb, ":%d {\n", listen)
	sb.WriteString("\tlayer4 {\n")
	fmt.Fprintf(&sb, "\t\t@m proxy %s\n", proto)
	fmt.Fprintf(&sb, "\t\troute @m { proxy %s }\n", quoteCaddyToken(target))
	sb.WriteString("\t}\n")
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String()
}

// tlsLine 生成站点的 tls 指令行，优先级：
//  1. Caddy 自动签发（ssl_auto=on）：不输出 tls 指令，由 Caddy 按站点域名自动
//     申请并续期公网证书（ACME），站点块以域名地址即自动启用 HTTPS；
//  2. 引用托管证书（ssl_cert_uuid）：把证书链与私钥写成文件后引用文件路径
//     （避免把多行 PEM 塞进 Caddyfile，也便于 Caddy 热加载）；docker 目标
//     把证书宿主机路径换算为容器内逻辑路径，未挂载时返回错误拦截建站；
//  3. 未引用托管证书但已启用 SSL：走 Caddy 内置 CA 自签（tls internal）；
//  4. 其余情况不输出 tls。
//
// 启用 TLS 选项（tls_options）时追加 protocols 子块限制协议版本。
func (s *ConfigSyncService) tlsLine(proxy *proxydata.ReverseProxy, target RenderTarget, adv *webengine.Advanced) (string, error) {
	protocols := ``
	if adv.TLSOptionsActive() {
		protocols = "\n\t\tprotocols " + caddyTLSProtocols(adv.TLSOptions.Protocols)
	}
	if proxy.SslAuto.IsOn() {
		if len(protocols) == 0 {
			return ``, nil
		}
		return "\ttls {" + protocols + "\n\t}\n", nil
	}
	if strings.Compare(proxy.SslCertUuid, ``) != 0 {
		certFile, keyFile, err := sslsvc.WriteSiteFiles(proxy.SslCertUuid)
		if err != nil {
			return ``, fmt.Errorf(`引用证书不可用: %w`, err)
		}
		certLogical, err := target.CertPath(certFile)
		if err != nil {
			return ``, err
		}
		keyLogical, err := target.CertPath(keyFile)
		if err != nil {
			return ``, err
		}
		if len(protocols) == 0 {
			return fmt.Sprintf("\ttls %s %s\n", quoteCaddyToken(certLogical), quoteCaddyToken(keyLogical)), nil
		}
		return fmt.Sprintf("\ttls %s %s {%s\n\t}\n", quoteCaddyToken(certLogical), quoteCaddyToken(keyLogical), protocols), nil
	}
	if len(protocols) == 0 {
		return "\ttls internal\n", nil
	}
	return "\ttls internal {" + protocols + "\n\t}\n", nil
}
