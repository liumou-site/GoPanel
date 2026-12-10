// panel_layout.go 1Panel 站点布局的探测与路径映射（从 webserver.go 拆出以控制单文件行数）。
package webserver

import (
	"os"
	"path/filepath"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// detectPanelSitesDir 探测站点配置目录是否为 1Panel 站点布局
// （conf.d 同级存在 sites 目录，站点反代片段拆在 sites/<主域名>/proxy/ 下）。
func detectPanelSitesDir(confDir string) string {
	if strings.Compare(strings.TrimSpace(confDir), ``) == 0 {
		return ``
	}
	dir := filepath.Join(filepath.Dir(filepath.Clean(confDir)), `sites`)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ``
}

// hostToLogical 按容器挂载把宿主机路径映射回容器内逻辑路径。
// 统一委托 model 层实现，与渲染层 SiteRoot / WAF 共用同一套目录边界判定。
func hostToLogical(mounts []servicemgrdata.MountInfo, hostPath string) string {
	return servicemgrdata.HostToLogical(mounts, hostPath)
}
