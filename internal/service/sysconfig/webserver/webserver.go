// Package webserver 站点配置落盘目标（Web 服务运行时）的抽象与探测。
//
// 参考 1Panel website 模块的 opNginx 分层（check/reload 与配置生成解耦），
// 把「配置写到哪、如何检查、如何重载」收敛到 Target 一处，同时覆盖两类安装形态：
//   - native：宿主机 systemd / 裸二进制安装的 nginx / openresty / caddy，
//     配置目录取清单候选（首个真实存在的），重载走 systemctl；
//   - docker：商店安装或自建容器运行的 openresty / nginx / caddy，
//     配置目录取容器挂载映射出的宿主机路径，检查/重载走 docker exec。
package webserver

import (
	"os"
	"path/filepath"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"
)

// 服务类型（与 configsync 的渲染类型一致）
const (
	KindNginx     = configpath.ServerKindNginx     // nginx
	KindOpenResty = configpath.ServerKindOpenResty // openresty
	KindCaddy     = configpath.ServerKindCaddy     // caddy
)

// webServerKinds 站点落盘目标的服务清单（顺序即展示顺序）
var webServerKinds = []string{KindNginx, KindOpenResty, KindCaddy}

// Target 一个可落盘的站点配置目标。
type Target struct {
	Key         string `json:"key"`          // 目标唯一键（kind@run_mode[:container]）
	Kind        string `json:"kind"`         // nginx / openresty / caddy
	DisplayName string `json:"display_name"` // 展示名
	RunMode     string `json:"run_mode"`     // native / docker（servicemgrdata.Mode*）
	Unit        string `json:"unit"`         // systemd unit（native）
	Container   string `json:"container"`    // 容器名（docker）
	ContainerID string `json:"container_id"` // 容器 ID（docker）
	LogicalDir  string `json:"logical_dir"`  // 容器内配置目录（docker；native 同 ConfDir）
	ConfDir     string `json:"conf_dir"`     // 宿主机视角的站点配置目录（写入目标）
	// 1Panel 站点布局（conf.d 同级存在 sites 目录）：反代 location 拆为
	// sites/<主域名>/proxy/*.conf 片段。SitesDir 宿主机视角（空=非该布局），
	// SitesLogical 容器内逻辑路径（配置内 include 引用；native 同 SitesDir）。
	PanelSitesDir     string `json:"panel_sites_dir"`
	PanelSitesLogical string `json:"panel_sites_logical"`
	// Mounts 容器挂载清单（docker 形态；宿主机路径 → 容器内逻辑路径换算用，
	// 见 waf_support.go 的 HostToLogical。native 恒为空）。
	Mounts []servicemgrdata.MountInfo `json:"-"`

	Installed bool   `json:"installed"` // 服务已安装
	Running   bool   `json:"running"`   // 服务运行中
	Writable  bool   `json:"writable"`  // 配置目录可写
	Version   string `json:"version"`   // 服务版本（探测到时）
	Warning   string `json:"warning"`   // 探测提示（如主配置缺 include）
}

// TargetKey 目标唯一键（kind + 运行形态 + 容器名）。
func (t *Target) TargetKey() string {
	if strings.Compare(t.RunMode, servicemgrdata.ModeDocker) == 0 {
		return t.Kind + `@docker:` + t.Container
	}
	return t.Kind + `@native`
}

// ParseKey 拆解目标键：kind 与容器选择（docker: 后为容器名）。
func ParseKey(key string) (kind, runMode, container string) {
	kind, rest, ok := strings.Cut(key, `@`)
	if !ok {
		return key, ``, ``
	}
	if mode, name, ok := strings.Cut(rest, `:`); ok {
		return kind, mode, name
	}
	return kind, rest, ``
}

// Targets 列出全部可落盘目标（native 与 docker 形态分别一条，互不吞并）。
func Targets() []*Target {
	out := make([]*Target, 0, len(webServerKinds)*2)
	for _, kind := range webServerKinds {
		for _, t := range []*Target{nativeTarget(kind), dockerTarget(kind)} {
			t.Key = t.TargetKey()
			out = append(out, t)
		}
	}
	return out
}

// ResolveTarget 按 Key 解析单个目标（未找到返回 nil）。
func ResolveTarget(key string) *Target {
	kind, runMode, container := ParseKey(key)
	kind = strings.ToLower(strings.TrimSpace(kind))
	var t *Target
	switch runMode {
	case servicemgrdata.ModeNative:
		t = nativeTarget(kind)
	case servicemgrdata.ModeDocker:
		t = dockerTarget(kind)
		if strings.Compare(container, ``) != 0 {
			t = dockerTargetWithSelection(kind, container)
		}
	}
	if t == nil || !t.Installed {
		return nil
	}
	t.Key = t.TargetKey()
	return t
}

// nativeTarget 原生安装形态目标（宿主机直接安装的 nginx/openresty/caddy）。
func nativeTarget(kind string) *Target {
	t := &Target{
		Kind:        kind,
		DisplayName: kindDisplayName(kind),
		RunMode:     servicemgrdata.ModeNative,
	}
	st := servicemgr.Svc.NativeStatus(kind)
	if st == nil {
		return t
	}
	t.Installed = st.Installed
	t.Running = st.Running
	t.Unit = st.Unit
	t.Version = st.Version
	if !t.Installed {
		return t
	}
	t.ConfDir = nativeConfDir(kind)
	t.LogicalDir = t.ConfDir
	if strings.Compare(t.ConfDir, ``) != 0 {
		t.Writable = dirWritable(t.ConfDir)
		t.Warning = nginxIncludeWarning(kind, t.ConfDir)
		t.PanelSitesDir = detectPanelSitesDir(t.ConfDir)
		t.PanelSitesLogical = t.PanelSitesDir
	}
	return t
}

// dockerTarget 容器形态目标（默认容器选择）。
func dockerTarget(kind string) *Target {
	return dockerTargetWithSelection(kind, ``)
}

// dockerTargetWithSelection 容器形态目标（container 指定多实例中的目标容器）。
func dockerTargetWithSelection(kind, containerID string) *Target {
	t := &Target{
		Kind:        kind,
		DisplayName: kindDisplayName(kind),
		RunMode:     servicemgrdata.ModeDocker,
	}
	st := servicemgr.Svc.StatusWithSelection(kind, containerID)
	if st == nil {
		return t
	}
	t.Installed = st.Installed
	t.Running = st.Running
	if st.Container != nil {
		t.Container = st.Container.Name
		t.ContainerID = st.Container.ID
		t.Mounts = st.Container.Mounts
	}
	t.Version = st.Version
	if strings.Compare(st.RunMode, servicemgrdata.ModeDocker) != 0 || st.Config == nil || strings.Compare(t.Container, ``) == 0 {
		// 服务以原生方式运行（无容器形态目标）
		t.Installed = false
		return t
	}
	// 站点配置目录：取首个有宿主机映射且存在的候选
	for _, dir := range st.Config.SiteDirs {
		if strings.Compare(dir.HostPath, ``) == 0 {
			continue
		}
		if info, err := os.Stat(dir.HostPath); err == nil && info.IsDir() {
			t.LogicalDir = dir.Path
			t.ConfDir = dir.HostPath
			break
		}
	}
	if strings.Compare(t.ConfDir, ``) == 0 && len(st.Config.SiteDirs) > 0 {
		t.Warning = `容器未挂载站点配置目录（` + strings.Join(siteDirPaths(st.Config.SiteDirs), `、`) +
			`），请在编排中挂载后重试`
	}
	if strings.Compare(t.ConfDir, ``) != 0 {
		t.Writable = dirWritable(t.ConfDir)
		t.PanelSitesDir = detectPanelSitesDir(t.ConfDir)
		if strings.Compare(t.PanelSitesDir, ``) != 0 && st.Container != nil {
			t.PanelSitesLogical = hostToLogical(st.Container.Mounts, t.PanelSitesDir)
		}
	}
	return t
}

// nativeConfDir 原生安装的站点配置目录（清单候选中首个存在的，回退面板配置路径）。
func nativeConfDir(kind string) string {
	for _, entry := range servicemgr.Catalog() {
		if strings.Compare(entry.Name, kind) != 0 {
			continue
		}
		for _, dir := range entry.SiteDirs {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				return dir
			}
		}
	}
	paths := configpath.EffectivePaths()
	switch kind {
	case KindOpenResty:
		return filepath.Join(paths.OpenResty.ConfigDir, `conf.d`)
	case KindCaddy:
		return paths.Caddy.ConfigDir
	default:
		return filepath.Join(paths.Nginx.ConfigDir, `conf.d`)
	}
}

// kindDisplayName 展示名。
func kindDisplayName(kind string) string {
	switch kind {
	case KindOpenResty:
		return `OpenResty`
	case KindCaddy:
		return `Caddy`
	default:
		return `NGINX`
	}
}

// siteDirPaths 提取候选目录的逻辑路径列表（提示信息用）。
func siteDirPaths(dirs []servicemgrdata.ConfigDir) []string {
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, d.Path)
	}
	return out
}

// dirWritable 目录是否可写（探针文件创建后即删）。
func dirWritable(dir string) bool {
	probe := filepath.Join(dir, `.gopanel_write_probe`)
	// #nosec G304,G703 -- 探针文件名固定，目录来自候选中立目录清单
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}
