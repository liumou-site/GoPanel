// main_config.go 主 Caddyfile 的自动生成（幂等）。
//
// 背景：面板管理 Caddy 时导出的是站点级片段（data/caddy/*.caddyfile），
// 需要一个主 Caddyfile 负责「全局监听端口 + import 站点片段 + GoPanel
// 后台自身反代」才能生效。此前独立 Caddy 容器模式要求部署时手动复制
// 一份主 Caddyfile，容易漏配。这里改为启动早期自动生成：
//
//   - 生成位置：面板托管的 caddy 配置目录（默认 data/caddy，与站点片段同目录）；
//   - 幂等：文件已存在（含用户自定义）则不覆盖；
//   - 编排约定：独立 Caddy 容器把该目录挂载为 /etc/caddy 并以
//     `caddy run --watch` 运行，写文件即自动重载，全程无需手动复制。
package configsync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"

	"go.uber.org/zap"
)

// 主 Caddyfile 模板依赖的环境变量（与 Caddy 容器 / 编排约定一致）
const (
	// envSiteAddress 站点地址（域名或 localhost）
	envSiteAddress = `SITE_ADDRESS`
	// envUpstream GoPanel 后台上游地址（compose 网络内用服务名访问）
	envUpstream = `GOPANEL_UPSTREAM`
	// envHTTPPort / envHTTPSPort Caddy 监听端口
	envHTTPPort  = `CADDY_HTTP_PORT`
	envHTTPSPort = `CADDY_HTTPS_PORT`

	// defaultUpstream 默认上游：独立 Caddy 容器模式下的 GoPanel 服务名
	defaultUpstream = `gopanel:12395`
)

// EnsureMainCaddyfile 幂等生成主 Caddyfile（启动早期调用）。
func EnsureMainCaddyfile() {
	path := filepath.Join(configpath.LocalConfigDir(), `Caddyfile`)
	if _, err := os.Stat(path); err == nil {
		return // 已存在（含用户自定义）则不覆盖
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		logger.Warn(`创建 caddy 配置目录失败`, zap.Error(err))
		return
	}
	content := mainCaddyfileContent()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		logger.Warn(`生成主 Caddyfile 失败`, zap.String(`path`, path), zap.Error(err))
		return
	}
	logger.Info(`已自动生成主 Caddyfile`, zap.String(`path`, path))
}

// mainCaddyfileContent 渲染主 Caddyfile 文本。
// 站点片段经 `import *.caddyfile` 引入（与主文件同目录，主文件本身
// 不含 .caddyfile 扩展名，不会被自身递归引入）。
func mainCaddyfileContent() string {
	addr := strings.TrimSpace(os.Getenv(envSiteAddress))
	if strings.Compare(addr, ``) == 0 {
		addr = `localhost`
	}
	upstream := strings.TrimSpace(os.Getenv(envUpstream))
	if strings.Compare(upstream, ``) == 0 {
		upstream = defaultUpstream
	}
	var sb strings.Builder
	sb.WriteString("{\n")
	fmt.Fprintf(&sb, "\thttp_port %s\n", envDefault(envHTTPPort, `80`))
	fmt.Fprintf(&sb, "\thttps_port %s\n", envDefault(envHTTPSPort, `443`))
	sb.WriteString("}\n\n")
	sb.WriteString("# 面板托管的站点片段（GoPanel 站点管理导出；--watch 下写文件即自动重载）\n")
	sb.WriteString("import *.caddyfile\n\n")
	fmt.Fprintf(&sb, "%s {\n", addr)
	fmt.Fprintf(&sb, "\treverse_proxy %s {\n", upstream)
	sb.WriteString("\t\theader_up X-Real-IP {remote_host}\n")
	sb.WriteString("\t}\n")
	sb.WriteString("}\n")
	return sb.String()
}

// envDefault 读取环境变量，空值时回退默认值
func envDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); strings.Compare(v, ``) != 0 {
		return v
	}
	return fallback
}
