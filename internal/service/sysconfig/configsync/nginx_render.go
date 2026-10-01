// nginx_render.go 数据库代理 → nginx 配置渲染（配置预览 / 导出用）。
// 与 caddy 渲染（config_sync_ops.go）共用站点字段，按类型输出 server / stream 块。
package configsync

import (
	"fmt"
	"strings"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
	sslsvc "cnb.cool/liumou.site/GoPanel/internal/service/ssl"

	"go.uber.org/zap"
)

// isNginxKind 服务类型是否为 nginx 系（nginx / openresty，配置语法一致，渲染共用）。
func isNginxKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case `nginx`, `openresty`:
		return true
	}
	return false
}

// RenderFor 按服务类型渲染单个网站配置。
// kind 为 nginx 系（nginx / openresty）时输出 nginx 配置，其余（含空）按 caddy 渲染（历史默认）。
func (s *ConfigSyncService) RenderFor(proxy *proxydata.ReverseProxy, kind string) (string, error) {
	if isNginxKind(kind) {
		return s.renderNginx(proxy, kind)
	}
	return s.renderProxy(proxy)
}

// ConfigFileName 按服务类型返回建议的配置文件名称。
func ConfigFileName(proxy *proxydata.ReverseProxy, kind string) string {
	name := safeFileName(proxy.Name)
	if isNginxKind(kind) {
		return name + `.conf`
	}
	return name + `.caddyfile`
}

// renderNginx 按类型分派 nginx 渲染（kind 用于授权文件路径解析）。
func (s *ConfigSyncService) renderNginx(proxy *proxydata.ReverseProxy, kind string) (string, error) {
	switch proxy.Type {
	case proxydata.SiteTypeTCP:
		return s.renderNginxStream(proxy), nil
	default: // reverse / static / sub_site 统一走 HTTP server 块
		return s.renderNginxHTTP(proxy, kind)
	}
}

// renderNginxHTTP 渲染 nginx HTTP server 块（反向代理 / 静态网站 / 子网站）。
func (s *ConfigSyncService) renderNginxHTTP(proxy *proxydata.ReverseProxy, kind string) (string, error) {
	// 反向代理 / 子网站：先取上游 dial（数据库绑定），再渲染 server 块
	if proxy.Type == proxydata.SiteTypeReverse || proxy.Type == proxydata.SiteTypeSub {
		dials, err := s.proxyDials(proxy.Id)
		if err != nil {
			return ``, err
		}
		return s.renderNginxReverseSite(proxy, dials, kind), nil
	}
	return s.renderNginxStaticSite(proxy, kind), nil
}

// renderNginxReverseSite 渲染反向代理 / 子网站的 nginx 配置（upstream + server 块）。
// dials 为空时回退本机端口监听，保证配置结构完整。
func (s *ConfigSyncService) renderNginxReverseSite(proxy *proxydata.ReverseProxy, dials []string, kind string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# status: %s\n", proxyStatusOf(proxy)))

	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	if len(dials) == 0 {
		dials = []string{fmt.Sprintf("127.0.0.1:%d", port)}
	}
	group := safeFileName(proxy.Name) + `_backend`
	sb.WriteString("upstream " + group + " {\n")
	for _, dial := range dials {
		sb.WriteString(fmt.Sprintf("\tserver %s;\n", dial))
	}
	switch proxy.LoadBalance {
	case `ip_hash`:
		sb.WriteString("\tip_hash;\n")
	case `least_conn`:
		sb.WriteString("\tleast_conn;\n")
	}
	sb.WriteString("}\n\n")

	ssl := proxy.SslEnabled == `on` || proxy.Protocol == `https`
	sb.WriteString("server {\n")
	if ssl {
		sb.WriteString(fmt.Sprintf("\tlisten %d ssl;\n", port))
	} else {
		sb.WriteString(fmt.Sprintf("\tlisten %d;\n", port))
	}
	if d := strings.TrimSpace(proxy.Domain); d != `` {
		sb.WriteString(fmt.Sprintf("\tserver_name %s;\n", d))
	} else {
		sb.WriteString("\tserver_name _;\n")
	}
	loc := strings.TrimSpace(proxy.Path)
	if loc == `` {
		loc = `/`
	}
	sb.WriteString(fmt.Sprintf("\tlocation %s {\n", loc))
	sb.WriteString(fmt.Sprintf("\t\tproxy_pass http://%s;\n", group))
	sb.WriteString("\t\tproxy_set_header Host $host;\n")
	sb.WriteString("\t\tproxy_set_header X-Real-IP $remote_addr;\n")
	sb.WriteString("\t\tproxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
	sb.WriteString("\t}\n")
	sb.WriteString(renderNginxSSLLines(proxy, ssl))
	sb.WriteString(s.renderNginxAuthLines(kind, proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String()
}

// renderNginxSSLLines 渲染 SSL 证书指令。
// 引用托管证书（ssl_cert_id）时写出真实的 ssl_certificate / ssl_certificate_key
// 文件路径（与 Caddy 渲染的 tlsLine 同源，文件由 ssl 服务幂等写出）；
// 未引用证书但启用 SSL 时输出注释占位，提示用户替换实际路径。
func renderNginxSSLLines(proxy *proxydata.ReverseProxy, ssl bool) string {
	if !ssl {
		return ``
	}
	if proxy.SslCertId > 0 {
		certFile, keyFile, err := sslsvc.WriteSiteFiles(proxy.SslCertId)
		if err != nil {
			logger.Error(`引用证书不可用，输出注释占位`,
				zap.Uint(`proxy_id`, proxy.Id), zap.Uint(`cert_id`, proxy.SslCertId), zap.Error(err))
		} else {
			return fmt.Sprintf("\tssl_certificate     %s;\n\tssl_certificate_key %s;\n",
				quoteNginxToken(certFile), quoteNginxToken(keyFile))
		}
	}
	name := safeFileName(proxy.Name)
	return "\t# 请替换为实际证书路径（面板托管的证书文件）\n" +
		"\t# ssl_certificate     /etc/nginx/ssl/" + name + ".pem;\n" +
		"\t# ssl_certificate_key /etc/nginx/ssl/" + name + ".key;\n"
}

// quoteNginxToken nginx 配置值转义（含空格或特殊字符时加引号）。
func quoteNginxToken(v string) string {
	if v == `` || strings.ContainsAny(v, " \t;#\"'") {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
	}
	return v
}

// renderNginxStaticSite 渲染静态网站的 nginx server 块（root + index）。
func (s *ConfigSyncService) renderNginxStaticSite(proxy *proxydata.ReverseProxy, kind string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# status: %s\n", proxyStatusOf(proxy)))

	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	ssl := proxy.SslEnabled == `on` || proxy.Protocol == `https`
	sb.WriteString("server {\n")
	if ssl {
		sb.WriteString(fmt.Sprintf("\tlisten %d ssl;\n", port))
	} else {
		sb.WriteString(fmt.Sprintf("\tlisten %d;\n", port))
	}
	if d := strings.TrimSpace(proxy.Domain); d != `` {
		sb.WriteString(fmt.Sprintf("\tserver_name %s;\n", d))
	} else {
		sb.WriteString("\tserver_name _;\n")
	}
	root := strings.TrimSpace(proxy.SiteDir)
	if root == `` {
		root = `/www/wwwroot/` + proxy.Name
	}
	sb.WriteString(fmt.Sprintf("\troot %s;\n", root))
	if idx := strings.TrimSpace(proxy.IndexFiles); idx != `` {
		fields := strings.FieldsFunc(idx, func(r rune) bool { return r == ',' || r == ' ' })
		ordered := make([]string, 0, len(fields))
		for _, f := range fields {
			if f != `` {
				ordered = append(ordered, f)
			}
		}
		if len(ordered) > 0 {
			sb.WriteString(fmt.Sprintf("\tindex %s;\n", strings.Join(ordered, ` `)))
		}
	}
	sb.WriteString(renderNginxSSLLines(proxy, ssl))
	sb.WriteString(s.renderNginxAuthLines(kind, proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String()
}

// renderNginxStream 渲染 nginx stream 块（TCP/UDP 四层代理）。
// 需 nginx 编译时启用 --with-stream，并将文件放入 stream 生效目录。
func (s *ConfigSyncService) renderNginxStream(proxy *proxydata.ReverseProxy) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# status: %s\n", proxyStatusOf(proxy)))
	sb.WriteString("# 四层代理：需 nginx 编译启用 --with-stream，且本文件需放入 stream 生效目录\n")
	target := strings.TrimSpace(proxy.ProxyTarget)
	if target == `` {
		target = `127.0.0.1:1`
	}
	sb.WriteString("stream {\n")
	sb.WriteString("\tserver {\n")
	if proxy.ListenPort > 0 {
		sb.WriteString(fmt.Sprintf("\t\tlisten %d %s;\n", proxy.ListenPort, proxy.ProxyProtocol))
	} else {
		sb.WriteString(fmt.Sprintf("\t\tlisten 1 %s;\n", proxy.ProxyProtocol))
	}
	sb.WriteString(fmt.Sprintf("\t\tproxy_pass %s;\n", target))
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
	if extra == `` {
		return ``
	}
	var sb strings.Builder
	sb.WriteString(indent + "# ---- 高级配置（面板下发） ----\n")
	for _, line := range strings.Split(extra, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == `` {
			sb.WriteString("\n")
			continue
		}
		sb.WriteString(indent + line + "\n")
	}
	return sb.String()
}
