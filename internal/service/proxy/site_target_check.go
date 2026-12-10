// site_target_check.go 建站前的「落盘目标可用性」前置校验。
//
// 站点是**建站即写盘**的：库里有记录、磁盘上就得有配置文件，而写盘与重载
// 都落在 DeployTarget 指向的 Web 服务上。目标不可用时，失败点会散落在四个
// 互不相干的地方 ——
//
//	目标没选且本机没装 Web 服务  → 落到 defaultTargetKey() 返回空串
//	目标服务没装               → ApplySite 里 "落盘目标不存在或服务未安装"
//	目标服务没跑               → 配置写下去了，reload 失败
//	配置目录不可写             → os.WriteFile 报 permission denied
//
// 前两条还勉强能看，后两条就是纯技术报错：用户看到「站点配置写盘失败，已撤销
// 建站: permission denied」，既不知道是哪个目录，也不知道该去哪儿改。
//
// 所以统一前置：**在落库之前**把目标状态查清并给一句能执行的话。判据全部来自
// websvcsrv.Targets()（探测结果），不猜 —— 探测不到的项不拦（见下方容忍规则）。
package proxy

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
)

// checkSiteTarget 校验站点落盘目标当前可用。
//
// 四种不可用各自成码：用户下一步动作完全不同（去装 / 去启动 / 去改权限 /
// 去选目标），合成一个「目标不可用」等于没说。
//
// 容忍规则（宁可漏拦不可误伤）：
//   - 目标**探测不到**（列表里没有这个 key）时不拦。列表由进程内探测得出，
//     容器化部署 / 探测超时都可能出现目标短暂缺失，此时拦下会把能建的站点
//     也挡在门外；让 ApplySite 那条明确报错兜底。
//   - 只拦 `Installed` 的目标的 Running / Writable：没装的目标不必再谈
//     「跑没跑」，先说最要紧的那件事。
func checkSiteTarget(targetKey string) error {
	key := trimSpace(targetKey)
	if strings.Compare(key, ``) == 0 {
		// 建站时未指定目标：由调用方用 defaultTargetKey() 兜底后才走到这里，
		// 走到空串说明本机确实一个可用的 Web 服务都没有。
		return berrors.New(berrors.CodeSiteTargetMissing,
			`本机没有可用的 Web 服务，无法写入站点配置。`+
				`请先安装 nginx / openresty / caddy（或在应用商店安装）后重试，并在建站时选择「部署服务」`)
	}
	target := websvcsrv.ResolveTarget(key)
	if target == nil {
		// ResolveTarget 对「未安装」与「目标不存在」都返回 nil，
		// 用 Targets() 再确认一次，把两种情况分开说。
		if known := findTarget(key); known != nil {
			return berrors.New(berrors.CodeSiteTargetNotInstalled,
				fmt.Sprintf(`Web 服务 %s 未安装，无法写入站点配置。`+
					`请先在应用商店安装该服务，或改选一个已安装的目标`, known.DisplayName))
		}
		return nil // 探测不到：不拦，交给写盘阶段报错（见文件头「容忍规则」）
	}
	return targetReadinessError(target)
}

// checkStaticSiteRoot 校验静态站根目录存在、是目录，且能被目标服务读取。
// docker 目标必须把宿主路径挂进容器，否则渲染出的 root 在容器里是空路径；
// 这类问题必须在落库前拦下，不能等 reload 成功后再让用户面对 404。
func checkStaticSiteRoot(targetKey, siteDir string) error {
	dir := strings.TrimSpace(siteDir)
	if err := validateStaticRootDir(dir); err != nil {
		return err
	}
	return checkStaticSiteMount(dir, websvcsrv.ResolveTarget(targetKey))
}

// validateStaticRootDir 校验目录本身（纯函数式片段，便于单测）。
func validateStaticRootDir(dir string) error {
	if strings.Compare(dir, ``) == 0 {
		return berrors.New(berrors.CodeSiteRootMissing, `静态站点根目录不能为空`)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return berrors.New(berrors.CodeSiteRootMissing,
			fmt.Sprintf(`静态站点根目录 %s 不存在或不是目录，请先创建目录`, dir))
	}
	return nil
}

// checkStaticSiteMount 校验根目录能被目标容器读取（target 为 nil 时容忍）。
func checkStaticSiteMount(dir string, target *websvcsrv.Target) error {
	if target == nil {
		return nil // 与 checkSiteTarget 同口径：探测不到时不误拦，写盘阶段兜底
	}
	if strings.Compare(target.HostToLogical(dir), ``) == 0 {
		return berrors.New(berrors.CodeSiteRootNotMounted,
			fmt.Sprintf(`静态站点根目录 %s 未被目标容器挂载，请把目录挂载进 %s 容器后重试`, dir, target.DisplayName))
	}
	return nil
}

// checkCertMount 校验引用证书的文件目录能被目标容器读取（docker 目标）。
// 证书路径渲染进配置后由网关进程读取，未挂载时容器内必然找不到文件；
// 与静态站根目录同口径：落库前拦下，而非等配置检查失败回滚。
func checkCertMount(targetKey, certUuid string) error {
	if strings.Compare(strings.TrimSpace(certUuid), ``) == 0 {
		return nil
	}
	target := websvcsrv.ResolveTarget(targetKey)
	if target == nil || !target.RunMode.IsContainer() {
		return nil // native / 探测不到：不拦
	}
	for _, p := range []string{sslsvc.CertPath(certUuid), sslsvc.KeyPath(certUuid)} {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if strings.Compare(target.HostToLogical(abs), ``) == 0 {
			return berrors.New(berrors.CodeSiteCertNotMounted,
				fmt.Sprintf(`证书文件目录未被目标容器挂载，请把面板 data/ssl 目录挂载进 %s 容器后重试`, target.DisplayName))
		}
	}
	return nil
}

// checkUpstreamReachability 校验反代上游节点在目标容器内可达。
// 非 host 网络的网关容器里，127.0.0.1 / ::1 / localhost 指向容器自身回环，
// 永远到不了宿主机服务——这类站点写盘/重载全绿但运行时 502，必须落库前拦下。
// host 网络 / native / 探测不到 / 未绑定上游：不拦。
func (s *Service) checkUpstreamReachability(m *proxydata.ReverseProxy, targetKey string) error {
	if strings.Compare(m.UpstreamUuid, ``) == 0 {
		return nil
	}
	if m.Type != proxydata.SiteTypeReverse && m.Type != proxydata.SiteTypeSub {
		return nil
	}
	target := websvcsrv.ResolveTarget(targetKey)
	if target == nil || target.HostNetwork() {
		return nil
	}
	dialMap, err := s.upsvc.DialDetails([]string{m.UpstreamUuid})
	if err != nil {
		return nil // 上游查询失败不在此拦，交给引用校验/渲染阶段
	}
	detail, ok := dialMap[m.UpstreamUuid]
	if !ok || detail == nil {
		return nil
	}
	for _, dial := range detail.Dials {
		if loopbackDial(dial) {
			return berrors.New(berrors.CodeSiteUpstreamUnreachable,
				fmt.Sprintf(`上游节点 %s 为回环地址，目标容器（%s）为非 host 网络，容器内无法访问宿主机服务。`+
					`请改用宿主机局域网 IP / 容器可达地址，或把网关容器改为 host 网络`, dial, target.DisplayName))
		}
	}
	return nil
}

// checkSslAuto 校验 Caddy 自动签发（ACME）的前置条件：仅 Caddy 目标支持，
// 且必须有站点域名（ACME 按域名申请证书）。nginx/openresty 无法自动申请，
// 仅监听端口（无域名）也无法签发——这两类在落库前拦下并给出整改方向。
func checkSslAuto(m *proxydata.ReverseProxy, targetKey string) error {
	if !m.SslAuto.IsOn() {
		return nil
	}
	if m.Type == proxydata.SiteTypeTCP {
		return berrors.New(berrors.CodeSiteSslAutoUnsupported, `TCP/UDP 四层代理不支持 SSL 自动签发`)
	}
	if strings.Compare(strings.TrimSpace(m.Domain), ``) == 0 {
		return berrors.New(berrors.CodeSiteSslAutoNoDomain,
			`Caddy 自动签发需要填写站点域名（按域名申请公网证书），请先填写域名或改用引用面板证书`)
	}
	target := websvcsrv.ResolveTarget(targetKey)
	if target != nil && !strings.EqualFold(target.Kind, `caddy`) {
		return berrors.New(berrors.CodeSiteSslAutoUnsupported,
			fmt.Sprintf(`Caddy 自动签发仅支持 Caddy 部署目标，当前目标 %s 不支持，请改选 Caddy 或引用面板托管证书`, target.DisplayName))
	}
	return nil
}

// checkLayer4Support 校验四层代理（TCP/UDP）目标的 L4 能力。
//
// 四层配置必须落在 Web 服务主配置的 stream 上下文里：nginx 家族的站点配置
// 统一写进 conf.d，而 conf.d 由主配置的 http {} 包含 —— 把渲染出的
// `stream { ... }` 写进去必然 "stream directive is not allowed here"，
// 只能等 nginx -t 失败后才回滚，用户看到的是没有整改方向的「配置检查未通过」。
// Caddy 走 layer4（mholt/caddy-l4）扩展，官方镜像未编译该模块。
//
// 因此建站前按目标类型直接拦下：判据来自目标探测结果，探测不到时按容忍规则
// 放行，由写盘阶段的报错兜底（与 checkSiteTarget 同口径）。
func checkLayer4Support(m *proxydata.ReverseProxy, targetKey string) error {
	if m.Type != proxydata.SiteTypeTCP {
		return nil
	}
	target := websvcsrv.ResolveTarget(targetKey)
	if target == nil {
		return nil
	}
	return layer4UnsupportedReason(target)
}

// layer4UnsupportedReason 按目标类型产出四层代理不支持的原因（纯函数，便于单测）。
// 返回 nil 表示该目标具备 L4 能力。
func layer4UnsupportedReason(target *websvcsrv.Target) error {
	if strings.EqualFold(target.Kind, `caddy`) {
		return berrors.New(berrors.CodeSiteL4Unsupported,
			fmt.Sprintf(`四层代理需要带 layer4 模块（caddy-l4）的 Caddy，%s 为官方镜像未编译该模块，写入后无法加载。`+
				`请改用 HTTP 类站点（反向代理 / 静态网站 / 子网站），或换用自行编译含 layer4 的 Caddy 目标`, target.DisplayName))
	}
	return berrors.New(berrors.CodeSiteL4Unsupported,
		fmt.Sprintf(`四层代理在 %s 上要求主配置存在 stream 上下文，而站点配置写入的 conf.d 位于 http 上下文内，`+
			`写入后会因 "stream directive is not allowed here" 无法加载。`+
			`请改用 HTTP 类站点（反向代理 / 静态网站 / 子网站）`, target.DisplayName))
}

// loopbackDial 判定 dial（host:port）的主机部分是否为回环地址。
func loopbackDial(dial string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(dial))
	if err != nil {
		host = strings.TrimSpace(dial)
	}
	host = strings.Trim(host, `[]`)
	if strings.EqualFold(host, `localhost`) {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// targetReadinessError 把探测结果翻译成预检结论（纯函数，便于单测）。
func targetReadinessError(target *websvcsrv.Target) error {
	if !target.Installed {
		return berrors.New(berrors.CodeSiteTargetNotInstalled,
			fmt.Sprintf(`Web 服务 %s 未安装，无法写入站点配置`, target.DisplayName))
	}
	if !target.Running {
		return berrors.New(berrors.CodeSiteTargetNotRunning,
			fmt.Sprintf(`Web 服务 %s 未运行，站点配置写下去也无法生效。`+
				`请先启动该服务（或容器）后重试`, target.DisplayName))
	}
	if !target.Writable {
		return berrors.New(berrors.CodeSiteTargetNotWritable,
			fmt.Sprintf(`Web 服务 %s 的配置目录不可写%s，请检查目录权限`,
				target.DisplayName, confDirHint(target.ConfDir)))
	}
	return nil
}

// confDirHint 把目录拼成提示里的一段（目录为空时不提，避免出现「目录不可写: 」）。
func confDirHint(dir string) string {
	if strings.Compare(dir, ``) == 0 {
		return ``
	}
	return `（` + dir + `）`
}

// findTarget 在探测结果里按 key 找目标（找不到返回 nil）。
func findTarget(key string) *websvcsrv.Target {
	for _, t := range websvcsrv.Targets() {
		if strings.EqualFold(t.Key, key) {
			return t
		}
	}
	return nil
}

// trimSpace 去首尾空白（本文件多处使用，独立出来避免 import 抖动）。
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

// isSpace 判定 ASCII 空白（建站目标键不会是 Unicode 空白）。
func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
