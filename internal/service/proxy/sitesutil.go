// sitesutil.go 站点扫描同步的辅助函数（nginx servicemgr 链路 + 通用工具）。
package proxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// servicemgrConfig 取目标服务的配置总览（native / docker 两形态）。
func servicemgrConfig(target *websvcsrv.Target) *servicemgrdata.ConfigInfo {
	if strings.Compare(target.RunMode, `docker`) == 0 {
		if st := servicemgr.Svc.StatusWithSelection(target.Kind, target.ContainerID); st != nil {
			return st.Config
		}
		return nil
	}
	if st := servicemgr.Svc.NativeStatus(target.Kind); st != nil {
		return st.Config
	}
	return nil
}

// hostSiteDirs 站点片段目录的宿主机路径集合（跳过无法映射的）。
func hostSiteDirs(cfg *servicemgrdata.ConfigInfo) []string {
	out := []string{}
	for _, d := range cfg.SiteDirs {
		if strings.Compare(d.HostPath, ``) != 0 {
			out = append(out, d.HostPath)
		}
	}
	return out
}

// resolveHostPath 把站点来源路径（容器内逻辑路径 / 宿主机路径）映射为宿主机路径。
func resolveHostPath(cfg *servicemgrdata.ConfigInfo, source string) string {
	source = strings.TrimSpace(source)
	if strings.Compare(source, ``) == 0 {
		return ``
	}
	for _, d := range cfg.SiteDirs {
		if strings.Compare(d.Path, ``) != 0 && strings.HasPrefix(source, d.Path+`/`) {
			return filepath.Join(d.HostPath, strings.TrimPrefix(source, d.Path+`/`))
		}
	}
	// native 模式 Source 即宿主机真实路径
	if _, err := os.Stat(source); err == nil {
		return source
	}
	return ``
}

// underAnyDir 判断路径是否位于任一片段目录下（只纳管片段文件）。
func underAnyDir(path string, dirs []string) bool {
	for _, dir := range dirs {
		if strings.HasPrefix(path, dir+`/`) {
			return true
		}
	}
	return false
}

// refreshScannedFields 以磁盘为准刷新镜像字段，有变更返回 true。
func refreshScannedFields(m *proxydata.ReverseProxy, site *servicemgrdata.SiteInfo) bool {
	domain := strings.Join(site.Domains, `,`)
	port := firstPort(site.Listen)
	siteDir := firstNonEmptyItem(site.Roots)
	siteType := siteTypeOf(site)
	changed := false
	if strings.Compare(m.Domain, domain) != 0 {
		m.Domain, changed = domain, true
	}
	if m.ListenPort != port {
		m.ListenPort, changed = port, true
	}
	if strings.Compare(m.SiteDir, siteDir) != 0 {
		m.SiteDir, changed = siteDir, true
	}
	if strings.Compare(m.Type, siteType) != 0 {
		m.Type, changed = siteType, true
	}
	return changed
}

// siteTypeOf 按解析结果推断站点类型：有反代后端即反向代理，否则静态网站。
func siteTypeOf(site *servicemgrdata.SiteInfo) string {
	if len(site.Upstreams) > 0 {
		return proxydata.SiteTypeReverse
	}
	return proxydata.SiteTypeStatic
}

// dialAddressHost 从 dial 地址提取 host（去掉端口部分；无端口原样返回）
func dialAddressHost(dial string) string {
	if i := strings.LastIndex(dial, `:`); i >= 0 {
		return dial[:i]
	}
	return dial
}

// dialAddressPort 从 dial 地址提取端口（缺省 80）
func dialAddressPort(dial string) int {
	if i := strings.LastIndex(dial, `:`); i >= 0 && i < len(dial)-1 {
		if port, err := strconv.Atoi(dial[i+1:]); err == nil {
			return port
		}
	}
	return 80
}

// siteFileName 配置文件去扩展名（含 .disabled 改名后缀）作为站点名。
func siteFileName(hostPath string) string {
	base := strings.TrimSuffix(filepath.Base(hostPath), `.disabled`)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// uniqueSiteName 生成不与既有站点重名的名称（重名追加序号，避免渲染文件互相覆盖）。
func uniqueSiteName(s *Service, base string) string {
	base = strings.TrimSpace(base)
	if strings.Compare(base, ``) == 0 {
		base = `site`
	}
	name := base
	for i := 2; ; i++ {
		rows, _, err := s.repo.List(&proxydata.QueryRequest{Name: strPtr(name), Size: -1})
		if err != nil || len(rows) == 0 {
			return name
		}
		name = fmt.Sprintf(`%s-%d`, base, i)
	}
}

// firstPort 取首个可解析的监听端口。
func firstPort(listens []string) int {
	for _, raw := range listens {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return 0
}

// firstNonEmptyItem 取首个非空项。
func firstNonEmptyItem(items []string) string {
	for _, item := range items {
		if strings.Compare(strings.TrimSpace(item), ``) != 0 {
			return item
		}
	}
	return ``
}

// strPtr 取字符串指针（查询参数可选语义）。
func strPtr(v string) *string { return &v }

// errorsIsNotFound 是否为记录不存在错误。
func errorsIsNotFound(err error) bool { return errors.Is(err, berrors.ErrNotFound) }

// scannedUpstreamNodes 把扫描到的 dial 列表转为后端节点明细
// （TxCreateWithUpstream 与站点同事务落库，节点按地址+端口复用或创建）。
func scannedUpstreamNodes(dials []string) []upstreamdata.Node {
	nodes := make([]upstreamdata.Node, 0, len(dials))
	for _, dial := range dials {
		nodes = append(nodes, upstreamdata.Node{
			Name:    dial,
			Address: dialAddressHost(dial),
			Port:    dialAddressPort(dial),
		})
	}
	return nodes
}
