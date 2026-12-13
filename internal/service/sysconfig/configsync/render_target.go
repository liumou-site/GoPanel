// render_target.go 站点渲染的落盘目标布局信息与渲染产物定义。
//
// webserver.Target 决定「配置写到哪」，本结构只携带渲染需要的子集
// （服务类型 + 配置目录 + 1Panel 站点布局根目录），避免渲染层反向依赖目标层。
package configsync

import (
	"fmt"
	"path/filepath"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// RenderTarget 站点渲染的落盘目标布局（webserver.Target 的渲染相关子集）。
type RenderTarget struct {
	Kind    string // 服务类型（nginx / openresty / caddy）
	ConfDir string // 主配置目录（宿主机视角；预览 / 导出场景可为空）
	// RunMode / Mounts 供静态站根路径换算：docker 目标必须把宿主机 site_dir
	// 映射成容器内路径，否则配置里的 root 无法被 Web 服务读取。
	RunMode servicemgrdata.RunMode
	Mounts  []servicemgrdata.MountInfo

	// 1Panel 站点布局：conf.d 同级的 sites/<主域名>/proxy/ 片段目录。
	// SitesDir 为宿主机视角根目录（空=非该布局）；SitesLogical 为
	// 容器内逻辑路径（docker 形态配置内引用必须用逻辑路径；native 同 SitesDir）。
	SitesDir     string
	SitesLogical string
}

// NewRenderTarget 仅按服务类型构造渲染目标（配置预览 / 导出场景）。
func NewRenderTarget(kind string) RenderTarget {
	return RenderTarget{Kind: kind}
}

// SiteRoot 把宿主机视角的静态站根目录换算成 Web 服务视角的路径。
// native / 预览空上下文原样返回；docker 按容器挂载做最长前缀映射，
// 没有挂载覆盖时返回明确错误，避免生成容器内读不到的 root。
func (t RenderTarget) SiteRoot(hostPath string) (string, error) {
	path := filepath.ToSlash(filepath.Clean(strings.TrimSpace(hostPath)))
	if strings.Compare(path, ``) == 0 || strings.Compare(path, `.`) == 0 {
		return ``, fmt.Errorf(`站点根目录为空，无法写入配置`)
	}
	if t.RunMode != servicemgrdata.ModeDocker {
		return path, nil
	}
	logical := servicemgrdata.HostToLogical(t.Mounts, path)
	if strings.Compare(logical, ``) == 0 {
		return ``, fmt.Errorf(`站点根目录 %s 未被目标容器挂载，请把目录挂载进容器后重试`, path)
	}
	return logical, nil
}

// CertPath 把证书/私钥的宿主机路径换算为 Web 服务视角的引用路径。
// native 原样返回（已为绝对路径）；docker 按容器挂载做最长前缀映射，
// 没有挂载覆盖时返回明确错误——容器读不到证书文件，建站必须拦截而非静默自签。
func (t RenderTarget) CertPath(hostPath string) (string, error) {
	path := filepath.ToSlash(filepath.Clean(strings.TrimSpace(hostPath)))
	if strings.Compare(path, ``) == 0 {
		return ``, fmt.Errorf(`证书文件路径为空，无法写入配置`)
	}
	if t.RunMode != servicemgrdata.ModeDocker {
		return path, nil
	}
	logical := servicemgrdata.HostToLogical(t.Mounts, path)
	if strings.Compare(logical, ``) == 0 {
		return ``, fmt.Errorf(`证书文件 %s 未被目标容器挂载，请把证书目录挂载进容器后重试`, path)
	}
	return logical, nil
}

// IsPanelLayout 是否 1Panel 站点布局（nginx 系且存在站点片段根目录）
func (t RenderTarget) IsPanelLayout() bool {
	return isNginxKind(t.Kind) && strings.Compare(t.SitesDir, ``) != 0
}

// SitesRoot 配置内引用站点片段目录用的路径（容器形态用逻辑路径）
func (t RenderTarget) SitesRoot() string {
	if strings.Compare(t.SitesLogical, ``) != 0 {
		return t.SitesLogical
	}
	return t.SitesDir
}

// SiteFile 渲染产物中的一个配置文件（主文件 + 布局附加片段）。
type SiteFile struct {
	Path    string // 宿主机绝对路径
	Content string // 文件内容
}

// panelSiteName 1Panel 布局的站点目录名：主域名优先（逗号/空格分隔取首个，
// 与 1Panel 的 sites/<域名>/ 目录约定一致），无域名回退站点名。
func panelSiteName(proxy *proxydata.ReverseProxy) string {
	fields := strings.FieldsFunc(proxy.Domain, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';'
	})
	for _, field := range fields {
		if strings.Compare(field, ``) != 0 {
			return safeFileName(field)
		}
	}
	return safeFileName(proxy.Name)
}

// PanelSnippetPath 1Panel 布局下站点的反代片段文件路径
// （sites/<主域名>/proxy/<站点名>.conf；非该布局返回空）。
func PanelSnippetPath(target RenderTarget, proxy *proxydata.ReverseProxy) string {
	if !target.IsPanelLayout() {
		return ``
	}
	return filepath.Join(target.SitesDir, panelSiteName(proxy), `proxy`, safeFileName(proxy.Name)+`.conf`)
}

// RenderFor 按服务类型渲染单个网站配置。
// kind 为 nginx 系（nginx / openresty）时输出 nginx 配置，其余（含空）按 caddy 渲染（历史默认）。
// 无落盘目录上下文（预览 / 导出），输出通用格式；落盘布局见 RenderForTarget。
func (s *ConfigSyncService) RenderFor(proxy *proxydata.ReverseProxy, kind string) (string, error) {
	if isNginxKind(kind) {
		content, _, err := s.renderNginx(proxy, NewRenderTarget(kind))
		return content, err
	}
	return s.renderProxy(proxy, NewRenderTarget(kind))
}

// RenderForTarget 按落盘目标渲染站点的全部配置文件（1Panel 布局时片段文件在前、
// 主文件在后，落盘方按此顺序写出以保证 include 目标先就位）。
func (s *ConfigSyncService) RenderForTarget(proxy *proxydata.ReverseProxy, target RenderTarget) ([]SiteFile, error) {
	var content string
	if isNginxKind(target.Kind) {
		var snippet *SiteFile
		var err error
		content, snippet, err = s.renderNginx(proxy, target)
		if err != nil {
			return nil, err
		}
		files := []SiteFile{}
		if snippet != nil {
			files = append(files, *snippet)
		}
		files = append(files, SiteFile{
			Path:    filepath.Join(target.ConfDir, ConfigFileName(proxy, target.Kind)),
			Content: content,
		})
		return files, nil
	}
	var err error
	content, err = s.renderProxy(proxy, target)
	if err != nil {
		return nil, err
	}
	return []SiteFile{{
		Path:    filepath.Join(target.ConfDir, ConfigFileName(proxy, target.Kind)),
		Content: content,
	}}, nil
}

// ConfigFileName 按服务类型返回建议的配置文件名称。
func ConfigFileName(proxy *proxydata.ReverseProxy, kind string) string {
	name := safeFileName(proxy.Name)
	if isNginxKind(kind) {
		return name + `.conf`
	}
	return name + `.caddyfile`
}

// renderNginx 按类型分派 nginx 渲染（reverse / sub 自行取上游 dial），
// 返回主文件内容与可选的布局片段文件（1Panel 布局反代 / 子网站）。
func (s *ConfigSyncService) renderNginx(proxy *proxydata.ReverseProxy, target RenderTarget) (string, *SiteFile, error) {
	if proxy.Type == proxydata.SiteTypeReverse || proxy.Type == proxydata.SiteTypeSub {
		runtimeProxy, dials, err := s.proxyRuntime(proxy)
		if err != nil {
			return ``, nil, err
		}
		return s.renderNginxReverseFiles(runtimeProxy, dials, target)
	}
	switch proxy.Type {
	case proxydata.SiteTypeTCP:
		return s.renderNginxStream(proxy), nil, nil
	default: // static 统一走 HTTP server 块（root/index 内联，与 1Panel 布局一致，无片段）
		content, err := s.renderNginxStaticSite(proxy, target)
		return content, nil, err
	}
}

// renderNginxWithDials 同 renderNginx，但使用调用方提供的 dial 列表（预览渲染用）。
// 只返回主文件内容（预览面向单文件展示）。
func (s *ConfigSyncService) renderNginxWithDials(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) (string, error) {
	if proxy.Type == proxydata.SiteTypeReverse || proxy.Type == proxydata.SiteTypeSub {
		main, _, err := s.renderNginxReverseFiles(proxy, dials, target)
		return main, err
	}
	switch proxy.Type {
	case proxydata.SiteTypeTCP:
		return s.renderNginxStream(proxy), nil
	default:
		return s.renderNginxStaticSite(proxy, target)
	}
}

// renderNginxReverseFiles 渲染反向代理 / 子网站：1Panel 布局拆为主文件 + 片段
// （location 迁入 sites/<主域名>/proxy/），否则单文件内联 location。
func (s *ConfigSyncService) renderNginxReverseFiles(proxy *proxydata.ReverseProxy, dials []string, target RenderTarget) (string, *SiteFile, error) {
	if target.IsPanelLayout() {
		main, err := s.renderNginxPanelMain(proxy, dials, target)
		if err != nil {
			return ``, nil, err
		}
		snippet := &SiteFile{
			Path:    PanelSnippetPath(target, proxy),
			Content: renderNginxPanelSnippet(proxy, dials),
		}
		return main, snippet, nil
	}
	content, err := s.renderNginxReverseSite(proxy, dials, target)
	return content, nil, err
}
