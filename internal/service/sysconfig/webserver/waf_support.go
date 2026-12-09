// waf_support.go WAF 容器模式所需的 webserver 扩展：
// 目标容器的挂载信息随 Target 暴露、宿主机路径 → 容器内逻辑路径换算、
// 「检查 + 重载」组合操作。供 waf 服务按目标形态分派，避免复刻探测逻辑。
package webserver

import (
	"path/filepath"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// CheckAndReload 检查目标服务配置语法并重载（native 与 docker 统一入口）。
// 检查未通过时不触发重载（与站点配置落盘链路同口径：先 -t 后 reload）。
func CheckAndReload(target *Target) error {
	if err := checkTarget(target); err != nil {
		return err
	}
	return reloadTarget(target)
}

// HostToLogical 把宿主机路径换算为「目标视角」的引用路径：
//   - native：容器内即宿主机，原样返回（POSIX 斜杠化）；
//   - docker：按目标容器挂载做最长前缀映射（复用 hostToLogical）；
//     没有任何挂载覆盖该路径时返回空串——调用方应视为「容器读不到该路径」，
//     给出挂载提示而不是编造一个无效路径。
func (t *Target) HostToLogical(hostPath string) string {
	hostPath = filepath.ToSlash(filepath.Clean(strings.TrimSpace(hostPath)))
	if strings.Compare(hostPath, ``) == 0 {
		return ``
	}
	if strings.Compare(t.RunMode, servicemgrdata.ModeDocker) != 0 {
		return hostPath
	}
	return hostToLogical(t.Mounts, hostPath)
}
