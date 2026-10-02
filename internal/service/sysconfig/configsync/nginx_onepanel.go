// nginx_onepanel.go 1Panel 站点布局的反向代理渲染。
//
// 1Panel 把反代 location 拆在 sites/<主域名>/proxy/*.conf 片段里（每条规则一个
// 文件，代理头集合含 WebSocket 升级与协议透传），主配置只留 server 块并以
// include 引入片段。面板对 1Panel 布局的目标（conf.d 同级存在 sites 目录）按
// 此格式落盘：主文件（conf.d/<站点>.conf）+ 片段文件
// （sites/<主域名>/proxy/<站点>.conf），与 1Panel 生成的站点同构互认。
package configsync

import (
	"fmt"
	"path"
	"strings"

	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
)

// renderNginxPanelMain 渲染 1Panel 布局的主文件（conf.d 内 server 块）。
// 反代规则不内联 location，经 include 引入站点片段目录；多后端时 upstream
// 组仍需定义在 http 上下文（主文件内），供片段 proxy_pass 引用。
func (s *ConfigSyncService) renderNginxPanelMain(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# status: %s\n", proxyStatusOf(proxy)))

	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	if len(dials) > 1 {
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
	sb.WriteString(renderNginxSSLLines(proxy, ssl))
	sb.WriteString(s.renderNginxAuthLines(target.Kind, proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	// include 精确指向本站片段文件（而非 1Panel 的 *.conf 通配）：面板接管
	// 已纳管站点重写主文件时，不会把 1Panel 既有同名路径片段一并引入造成
	// duplicate location；同域名多个子站点也可各自携带片段互不干扰
	include := path.Join(target.SitesRoot(), panelSiteName(proxy), `proxy`, safeFileName(proxy.Name)+`.conf`)
	sb.WriteString(fmt.Sprintf("\tinclude %s;\n", quoteNginxToken(include)))
	sb.WriteString("}\n")
	return sb.String()
}

// renderNginxPanelSnippet 渲染 1Panel 布局的反代片段：
// location 块 + 1Panel 标准代理头（Host / 真实 IP / WebSocket 升级 / 协议端口透传）。
// 单后端直接 proxy_pass，多后端引用主文件内的 upstream 组。
func renderNginxPanelSnippet(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) string {
	pass := nginxPanelProxyPass(proxy, dials)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# status: %s\n", proxyStatusOf(proxy)))
	sb.WriteString(fmt.Sprintf("location ^~ %s {\n", proxy.PathPrefix()))
	sb.WriteString(fmt.Sprintf("\tproxy_pass %s;\n", pass))
	sb.WriteString("\tproxy_set_header Host $host;\n")
	sb.WriteString("\tproxy_set_header X-Real-IP $remote_addr;\n")
	sb.WriteString("\tproxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
	sb.WriteString("\tproxy_set_header REMOTE-HOST $remote_addr;\n")
	sb.WriteString("\tproxy_set_header Upgrade $http_upgrade;\n")
	sb.WriteString("\tproxy_set_header Connection $http_connection;\n")
	sb.WriteString("\tproxy_set_header X-Forwarded-Proto $scheme;\n")
	sb.WriteString("\tproxy_set_header X-Forwarded-Port $server_port;\n")
	sb.WriteString("\tproxy_http_version 1.1;\n")
	sb.WriteString("\tproxy_ssl_server_name off;\n")
	sb.WriteString("\tproxy_ssl_name $proxy_host;\n")
	sb.WriteString("}\n")
	return sb.String()
}

// nginxPanelProxyPass 片段的 proxy_pass 目标：
// 单后端直连；多后端引用 upstream 组（组名与主文件渲染保持一致）；
// 无后端回退本机监听端口（与通用渲染的兜底一致，保证配置结构完整）。
func nginxPanelProxyPass(proxy *proxydata.ReverseProxy, dials []string) string {
	if len(dials) == 1 {
		return `http://` + dials[0]
	}
	if len(dials) > 1 {
		return `http://` + safeFileName(proxy.Name) + `_backend`
	}
	port := proxy.ListenPort
	if port <= 0 {
		port = 80
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}
