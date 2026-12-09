// config_sync_render.go Caddy 站点渲染细节（reverse / static / layer4 / tls）。
package configsync

import (
	"fmt"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"

	"go.uber.org/zap"
)

// renderReverseSite 渲染 Caddy HTTP 站点块（反向代理 / 子网站）。
func (s *ConfigSyncService) renderReverseSite(proxy *proxydata.ReverseProxy, dials []string) (string, error) {
	domain := proxy.DisplayDomain()
	var sb strings.Builder
	// 状态标记：导出文件自带 status 指纹，导入/导出可据此识别"仅状态变更"的文件
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString(domain + " {\n")
	if strings.Compare(proxy.SslEnabled, `on`) == 0 || strings.Compare(proxy.Protocol, `https`) == 0 {
		sb.WriteString(s.tlsLine(proxy))
	}
	// 无上游后端（站点尚未绑定上游）时回退本机端口，保证 reverse_proxy 参数完整；
	// Caddyfile 的 reverse_proxy 不接受空参数列表，否则整份配置加载失败
	// （nginx 渲染同口径回退 127.0.0.1:<端口>，两侧行为保持一致）。
	dialList := strings.Join(reverseDialsOrFallback(proxy, dials), " ")
	policy := caddyLoadBalancePolicy(proxy.LoadBalance)
	if strings.Compare(proxy.PathPrefix(), `/`) != 0 {
		// 注意：Caddyfile 的 handle_path 参数本身即带通配（/api*），不要再补 *
		fmt.Fprintf(&sb, "\thandle_path %s {\n", proxy.PathPrefix())
		sb.WriteString("\t\treverse_proxy " + dialList + policy + "\n")
		sb.WriteString("\t}\n")
	} else {
		sb.WriteString("\treverse_proxy " + dialList + policy + "\n")
	}
	sb.WriteString(s.renderCaddyAuthLines(proxy, "\t"))
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String(), nil
}

// renderStatic 渲染静态网站（root + file_server）。
func (s *ConfigSyncService) renderStatic(proxy *proxydata.ReverseProxy) string {
	domain := proxy.DisplayDomain()
	var sb strings.Builder
	fmt.Fprintf(&sb, "# status: %s\n", proxyStatusOf(proxy))
	sb.WriteString(domain + " {\n")
	if strings.Compare(proxy.SslEnabled, `on`) == 0 || strings.Compare(proxy.Protocol, `https`) == 0 {
		sb.WriteString(s.tlsLine(proxy))
	}
	root := strings.TrimSpace(proxy.SiteDir)
	if strings.Compare(root, ``) == 0 {
		root = `/www/wwwroot/` + proxy.Name
	}
	fmt.Fprintf(&sb, "\troot * %s\n", quoteCaddyToken(root))
	// 默认文档：file_server 原生按 index.html/index.htm 顺序查找；
	// 面板自定义默认文档（逗号分隔）转换为 try_files 保证顺序。
	if idx := strings.TrimSpace(proxy.IndexFiles); strings.Compare(idx, ``) != 0 {
		fields := strings.FieldsFunc(idx, func(r rune) bool { return r == ',' || r == ' ' })
		ordered := make([]string, 0, len(fields))
		for _, f := range fields {
			if strings.Compare(f, ``) != 0 {
				ordered = append(ordered, f)
			}
		}
		if len(ordered) > 0 {
			try := strings.Join(ordered, ` `)
			fmt.Fprintf(&sb, "\ttry_files {path} %s\n", try)
		}
	}
	sb.WriteString(s.renderCaddyAuthLines(proxy, "\t"))
	sb.WriteString("\tfile_server\n")
	sb.WriteString(renderExtraConfig(proxy.ExtraConfig, "\t"))
	sb.WriteString("}\n")
	return sb.String()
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
	proto := strings.TrimSpace(proxy.ProxyProtocol)
	if strings.Compare(proto, ``) == 0 {
		proto = `tcp`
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

// tlsLine 生成站点的 tls 指令行，三档优先级：
//  1. 引用托管证书（ssl_cert_uuid）：把证书链与私钥写成文件后引用文件路径
//     （避免把多行 PEM 塞进 Caddyfile，也便于 Caddy 热加载）；
//  2. 未引用托管证书但已启用 SSL：走 Caddy 内置 CA 自签（tls internal）；
//  3. 其余情况不输出 tls。
func (s *ConfigSyncService) tlsLine(proxy *proxydata.ReverseProxy) string {
	if strings.Compare(proxy.SslCertUuid, ``) != 0 {
		certFile, keyFile, err := sslsvc.WriteSiteFiles(proxy.SslCertUuid)
		if err != nil {
			logger.Error(`引用证书不可用，回退 Caddy 内置自签`,
				zap.String(`proxy_uuid`, proxy.Uuid), zap.String(`cert_uuid`, proxy.SslCertUuid), zap.Error(err))
			return "\ttls internal\n"
		}
		return fmt.Sprintf("\ttls %s %s\n", quoteCaddyToken(certFile), quoteCaddyToken(keyFile))
	}
	return "\ttls internal\n"
}
