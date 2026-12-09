// model.go 系统服务管理域的领域结构体与领域方法。
//
// 面板通过 systemd（或容器内的替代实现）托管 nginx / caddy / openresty 等 Web 服务，
// 环境结构体用于向用户解释容器/宿主机差异与权限限制。
package servicemgr

import (
	posix "path"
	"path/filepath"
	"strings"
)

// Entry 服务清单条目（catalog 注册项）。
type Entry struct {
	Name        string           // 服务标识（前端传参用，如 nginx / caddy）
	DisplayName string           // 展示名
	Description string           // 一句话说明
	Units       []string         // 候选 systemd unit（按顺序取第一个存在的）
	Binaries    []string         // 候选二进制路径（用于安装探测与版本读取，支持 * 通配）
	VersionArgs []string         // 版本命令参数（追加在二进制后）
	ConfigFiles []ConfigFileSpec // 候选主配置文件（容器/宿主机内绝对路径，支持 * 通配）
	SiteDirs    []string         // 候选站点配置目录（容器/宿主机内绝对路径）
	ImageHints  []string         // Docker 镜像识别关键字（服务以容器运行时匹配）
	Ports       []int            // 候选监听端口（数据库类服务探测/纳管建议值）
}

// ConfigFileSpec 主配置文件候选路径与说明。
type ConfigFileSpec struct {
	Path        string // 配置文件绝对路径
	Description string // 用途说明
}

// ValidAction 是否为受支持的 systemd 生命周期操作
func (e *Entry) ValidAction(action string) bool {
	switch action {
	case `start`, `stop`, `restart`, `reload`, `enable`, `disable`:
		return true
	}
	return false
}

// AllowsPath 逻辑路径是否属于该服务的配置读取白名单
// （主配置文件本身，或位于站点配置目录内），防止任意文件读取。
// 主配置路径支持 * 通配（如 PostgreSQL 的多版本配置目录）。
func (e *Entry) AllowsPath(path string) bool {
	for _, f := range e.ConfigFiles {
		if strings.Compare(f.Path, path) == 0 {
			return true
		}
		if strings.Contains(f.Path, `*`) {
			if matched, err := filepath.Match(f.Path, path); err == nil && matched {
				return true
			}
		}
	}
	for _, dir := range e.SiteDirs {
		if PathWithinMount(path, dir) {
			return true
		}
	}
	return false
}

// PathWithinMount path 是否等于 base 或位于 base 目录内。
// 先做 Clean 消解 `..`（防路径穿越），再归一两侧尾部斜杠
// （`/etc/nginx` 与 `/etc/nginx/` 视为同一目录）。
func PathWithinMount(path, base string) bool {
	if strings.Compare(path, ``) != 0 {
		path = posix.Clean(filepath.ToSlash(path))
	}
	if strings.Compare(path, `/`) != 0 {
		path = strings.TrimSuffix(path, `/`)
	}
	if strings.Compare(base, `/`) != 0 {
		base = strings.TrimSuffix(base, `/`)
	}
	if strings.Compare(path, base) == 0 {
		return true
	}
	return len(path) > len(base)+1 && strings.Compare(path[:len(base)+1], base+`/`) == 0
}

// HostToLogical 按容器挂载把宿主机路径映射回容器内逻辑路径（最长 Source
// 前缀优先；无挂载覆盖返回空）。bind / volume 两种挂载类型均参与映射，
// 渲染进容器配置的路径（如 WAF 规则文件）统一用此换算。
func HostToLogical(mounts []MountInfo, hostPath string) string {
	hostPath = filepath.ToSlash(filepath.Clean(strings.TrimSpace(hostPath)))
	if strings.Compare(hostPath, ``) == 0 || strings.Compare(hostPath, `.`) == 0 {
		return ``
	}
	best := -1
	for i := range mounts {
		m := &mounts[i]
		if (strings.Compare(m.Type, `bind`) != 0 && strings.Compare(m.Type, `volume`) != 0) || strings.Compare(m.Destination, ``) == 0 || strings.Compare(m.Source, ``) == 0 {
			continue
		}
		source := strings.TrimSuffix(m.Source, `/`)
		if PathWithinMount(hostPath, source) && (best < 0 || len(m.Source) > len(mounts[best].Source)) {
			best = i
		}
	}
	if best < 0 {
		return ``
	}
	rel := strings.TrimPrefix(hostPath, strings.TrimSuffix(mounts[best].Source, `/`))
	return filepath.ToSlash(filepath.Join(mounts[best].Destination, rel))
}
