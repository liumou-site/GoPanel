// nginx_render.go 数据库代理 → nginx 配置渲染（配置预览 / 导出用）。
// 与 caddy 渲染（config_sync_ops.go）共用站点字段，按类型输出 server / stream 块。
package configsync

import (
	"fmt"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webengine"

	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
)

// isNginxKind 服务类型是否为 nginx 系（nginx / openresty，配置语法一致，渲染共用）。
func isNginxKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case `nginx`, `openresty`:
		return true
	}
	return false
}

// renderNginxReverseSite 渲染反向代理 / 子网站的 nginx 配置（upstream + server 块，
// location 内联——通用格式）。仅历史未绑定上游的站点在 dials 为空时回退本机端口。
func (s *ConfigSyncService) renderNginxReverseSite(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) (string, error) {
	adv, err := webengine.Parse(proxy.AdvancedConfig)
	if err != nil {
		return ``, err
	}
	sfx := webengine.Suffix(proxy.Uuid, proxy.Name)
	var sb strings.Builder
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString(nginxWSMap(sfx))
	sb.WriteString(nginxAdvancedTop(adv, sfx))

	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	// 未绑定上游时回退本机端口（与 caddy 渲染同口径，见 reverseDialsOrFallback）。
	dials = reverseDialsOrFallback(proxy, dials)
	group := safeFileName(proxy.Name) + `_backend`
	sb.WriteString("upstream " + group + " {\n")
	for _, dial := range dials {
		fmt.Fprintf(&sb, "\tserver %s;\n", safeConfigValue(dial))
	}
	switch proxy.LoadBalance {
	case enum.LoadBalanceIPHash:
		sb.WriteString("\tip_hash;\n")
	case enum.LoadBalanceLeastConn:
		sb.WriteString("\tleast_conn;\n")
	}
	sb.WriteString("}\n\n")

	ssl := proxy.SslEnabled.IsOn() || proxy.Protocol == proxydata.SiteProtocolHTTPS
	sb.WriteString("server {\n")
	if ssl {
		fmt.Fprintf(&sb, "\tlisten %d ssl;\n", port)
	} else {
		fmt.Fprintf(&sb, "\tlisten %d;\n", port)
	}
	if d := safeConfigValue(strings.TrimSpace(proxy.Domain)); strings.Compare(d, ``) != 0 {
		fmt.Fprintf(&sb, "\tserver_name %s;\n", d)
	} else {
		sb.WriteString("\tserver_name _;\n")
	}
	sb.WriteString(nginxAdvancedServer(adv, sfx, ssl, proxy.Type))
	loc := safeConfigValue(strings.TrimSpace(proxy.Path))
	if strings.Compare(loc, ``) == 0 {
		loc = `/`
	}
	fmt.Fprintf(&sb, "\tlocation %s {\n", loc)
	fmt.Fprintf(&sb, "\t\tproxy_pass http://%s;\n", group)
	sb.WriteString("\t\tproxy_set_header Host $host;\n")
	sb.WriteString("\t\tproxy_set_header X-Real-IP $remote_addr;\n")
	sb.WriteString("\t\tproxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
	sb.WriteString(nginxWSLocationLines(sfx))
	sb.WriteString(nginxAdvancedLocation(adv))
	sb.WriteString("\t}\n")
	sslLines, err := renderNginxSSLLines(proxy, ssl, target)
	if err != nil {
		return ``, err
	}
	sb.WriteString(sslLines)
	sb.WriteString(s.renderNginxAuthLines(target.Kind, proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString(s.renderWafServerLines(proxy.Uuid, "\t"))
	sb.WriteString("}\n")
	sb.WriteString(nginxHTTPSRedirectServer(proxy, adv, ssl))
	return sb.String(), nil
}

// renderNginxSSLLines 渲染 SSL 证书指令。
// 引用托管证书（ssl_cert_uuid）时写出真实的 ssl_certificate / ssl_certificate_key
// 文件路径（与 Caddy 渲染的 tlsLine 同源，文件由 ssl 服务幂等写出）；
// docker 目标把证书宿主机路径换算为容器内逻辑路径，未挂载时返回错误拦截建站；
// 未引用证书但启用 SSL 时输出注释占位，提示用户替换实际路径。
func renderNginxSSLLines(proxy *proxydata.ReverseProxy, ssl bool, target RenderTarget) (string, error) {
	if !ssl {
		return ``, nil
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
		return fmt.Sprintf("\tssl_certificate     %s;\n\tssl_certificate_key %s;\n",
			quoteNginxToken(certLogical), quoteNginxToken(keyLogical)), nil
	}
	name := safeFileName(proxy.Name)
	return "\t# 请替换为实际证书路径（面板托管的证书文件）\n" +
		"\t# ssl_certificate     /etc/nginx/ssl/" + name + ".pem;\n" +
		"\t# ssl_certificate_key /etc/nginx/ssl/" + name + ".key;\n", nil
}

// quoteNginxToken nginx 配置值转义（含空格或特殊字符时加引号）。
func quoteNginxToken(v string) string {
	if strings.Compare(v, ``) == 0 || strings.ContainsAny(v, " \t;#\"'") {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
	}
	return v
}

// safeConfigValue 渲染前的最后一道防线：字段已由业务层校验，这里再把控制
// 字符与配置分隔符替换为下划线，避免从磁盘同步 / 历史数据带进来的脏值
// 破坏配置结构或注入额外指令。
func safeConfigValue(v string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\t', ';', '{', '}', '"', '\'', '#', '`':
			return '_'
		}
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, v)
}

// renderNginxStaticSite 渲染静态网站的 nginx server 块（root + index）。
// docker 目标的 root 写容器内逻辑路径，与 Caddy 静态站保持同口径。
func (s *ConfigSyncService) renderNginxStaticSite(proxy *proxydata.ReverseProxy, target RenderTarget) (string, error) {
	adv, err := webengine.Parse(proxy.AdvancedConfig)
	if err != nil {
		return ``, err
	}
	sfx := webengine.Suffix(proxy.Uuid, proxy.Name)
	var sb strings.Builder
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString(nginxAdvancedTop(adv, sfx))

	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	ssl := proxy.SslEnabled.IsOn() || proxy.Protocol == proxydata.SiteProtocolHTTPS
	sb.WriteString("server {\n")
	if ssl {
		fmt.Fprintf(&sb, "\tlisten %d ssl;\n", port)
	} else {
		fmt.Fprintf(&sb, "\tlisten %d;\n", port)
	}
	if d := safeConfigValue(strings.TrimSpace(proxy.Domain)); strings.Compare(d, ``) != 0 {
		fmt.Fprintf(&sb, "\tserver_name %s;\n", d)
	} else {
		sb.WriteString("\tserver_name _;\n")
	}
	root := safeConfigValue(strings.TrimSpace(proxy.SiteDir))
	if strings.Compare(root, ``) == 0 {
		root = `/www/wwwroot/` + safeFileName(proxy.Name)
	}
	siteRoot, err := target.SiteRoot(root)
	if err != nil {
		return ``, err
	}
	fmt.Fprintf(&sb, "\troot %s;\n", safeConfigValue(siteRoot))
	if idx := safeConfigValue(strings.TrimSpace(proxy.IndexFiles)); strings.Compare(idx, ``) != 0 {
		fields := strings.FieldsFunc(idx, func(r rune) bool { return r == ',' || r == ' ' })
		ordered := make([]string, 0, len(fields))
		for _, f := range fields {
			if strings.Compare(f, ``) != 0 {
				ordered = append(ordered, f)
			}
		}
		if len(ordered) > 0 {
			fmt.Fprintf(&sb, "\tindex %s;\n", strings.Join(ordered, ` `))
		}
	}
	sb.WriteString(nginxAdvancedServer(adv, sfx, ssl, proxy.Type))
	sslLines, err := renderNginxSSLLines(proxy, ssl, target)
	if err != nil {
		return ``, err
	}
	sb.WriteString(sslLines)
	sb.WriteString(s.renderNginxAuthLines(target.Kind, proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString(s.renderWafServerLines(proxy.Uuid, "\t"))
	sb.WriteString("}\n")
	sb.WriteString(nginxHTTPSRedirectServer(proxy, adv, ssl))
	return sb.String(), nil
}

// renderNginxStream 渲染 nginx stream 块（TCP/UDP 四层代理）。
// 需 nginx 编译时启用 --with-stream，并将文件放入 stream 生效目录。
func (s *ConfigSyncService) renderNginxStream(proxy *proxydata.ReverseProxy) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString("# 四层代理：需 nginx 编译启用 --with-stream，且本文件需放入 stream 生效目录\n")
	target := safeConfigValue(strings.TrimSpace(proxy.ProxyTarget))
	if strings.Compare(target, ``) == 0 {
		target = `127.0.0.1:1`
	}
	sb.WriteString("stream {\n")
	sb.WriteString("\tserver {\n")
	if proxy.ListenPort > 0 {
		fmt.Fprintf(&sb, "\t\tlisten %d %s;\n", proxy.ListenPort, safeConfigValue(string(proxy.ProxyProtocol)))
	} else {
		fmt.Fprintf(&sb, "\t\tlisten 1 %s;\n", safeConfigValue(string(proxy.ProxyProtocol)))
	}
	fmt.Fprintf(&sb, "\t\tproxy_pass %s;\n", target)
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t\t"))
	sb.WriteString("\t}\n")
	sb.WriteString("}\n")
	return sb.String()
}

// renderExtraConfig 把站点的高级配置片段按块内缩进逐行渲染。
// 内容保持用户原样（仅统一换行与去行尾空白），空行输出空行，
// 由调用方保证插入位置为配置块内部（nginx server/stream 块、caddy 站点块）。
func renderExtraConfig(extra, indent string) string {
	extra = strings.ReplaceAll(strings.TrimSpace(extra), "\r\n", "\n")
	if strings.Compare(extra, ``) == 0 {
		return ``
	}
	var sb strings.Builder
	sb.WriteString(indent + "# ---- 高级配置（面板下发） ----\n")
	for _, line := range strings.Split(extra, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.Compare(strings.TrimSpace(line), ``) == 0 {
			sb.WriteString("\n")
			continue
		}
		sb.WriteString(indent + line + "\n")
	}
	return sb.String()
}
