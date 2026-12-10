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
	Key         string                 `json:"key"`          // 目标唯一键（kind@run_mode[:container]）
	Kind        string                 `json:"kind"`         // nginx / openresty / caddy
	DisplayName string                 `json:"display_name"` // 展示名
	RunMode     servicemgrdata.RunMode `json:"run_mode"`     // native / docker
	Unit        string                 `json:"unit"`         // systemd unit（native）
	Container   string                 `json:"container"`    // 容器名（docker）
	ContainerID string                 `json:"container_id"` // 容器 ID（docker；目标键与 exec 路由均用 ID）
	NetworkMode string                 `json:"network_mode"` // 容器网络模式（host/bridge/自定义；native 为空）
	Remote      bool                   `json:"remote"`       // 容器运行在远程引擎（面板本机无法写盘）
	LogicalDir  string                 `json:"logical_dir"`  // 容器内配置目录（docker；native 同 ConfDir）
	ConfDir     string                 `json:"conf_dir"`     // 宿主机视角的站点配置目录（写入目标）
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

// TargetKey 目标唯一键（kind + 运行形态 + 容器 ID）。
// docker 用容器 ID 而非容器名：ID 全局唯一，跨引擎同名容器不会键冲突，
// 且与 selectContainer / ContainerExec 的 ID 路由口径一致。未探测到容器实例时
// 容器段为空，解析时按「默认实例」处理。
func (t *Target) TargetKey() string {
	if t.RunMode.IsContainer() {
		return t.Kind + `@docker:` + t.ContainerID
	}
	return t.Kind + `@native`
}

// ParseKey 拆解目标键：kind 与容器选择（docker: 后为容器 ID）。
func ParseKey(key string) (kind string, runMode servicemgrdata.RunMode, container string) {
	kind, rest, ok := strings.Cut(key, `@`)
	if !ok {
		return key, ``, ``
	}
	if mode, ref, ok := strings.Cut(rest, `:`); ok {
		return kind, servicemgrdata.RunMode(mode), ref
	}
	return kind, servicemgrdata.RunMode(rest), ``
}

// Targets 列出全部可落盘目标：每个 kind 的 native 形态一条，docker 形态
// 逐容器实例各一条（多实例不再只暴露默认选中者，键以容器 ID 区分）。
func Targets() []*Target {
	out := make([]*Target, 0, len(webServerKinds)*2)
	for _, kind := range webServerKinds {
		out = append(out, withKey(nativeTarget(kind)))
		for _, st := range servicemgr.Svc.AllContainerStatuses(kind) {
			out = append(out, withKey(dockerTargetFromStatus(kind, st)))
		}
	}
	return out
}

// withKey 回填目标唯一键。
func withKey(t *Target) *Target {
	t.Key = t.TargetKey()
	return t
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

// dockerTargetWithSelection 容器形态目标（selector 指定多实例中的目标容器，
// 支持容器 ID 或历史容器名；空或未命中回退默认选择）。
func dockerTargetWithSelection(kind, selector string) *Target {
	return dockerTargetFromStatus(kind, servicemgr.Svc.StatusWithSelection(kind, selector))
}

// dockerTargetFromStatus 由容器感知状态构建落盘目标（多实例枚举与单实例解析共用）。
func dockerTargetFromStatus(kind string, st *servicemgrdata.Status) *Target {
	t := &Target{
		Kind:        kind,
		DisplayName: kindDisplayName(kind),
		RunMode:     servicemgrdata.ModeDocker,
	}
	if st == nil {
		return t
	}
	t.Installed = st.Installed
	t.Running = st.Running
	if st.Container != nil {
		t.Container = st.Container.Name
		t.ContainerID = st.Container.ID
		t.NetworkMode = st.Container.NetworkMode
		t.Mounts = st.Container.Mounts
		t.Remote = servicemgr.Svc.ContainerIsRemote(st.Container.ID)
		t.DisplayName = kindDisplayName(kind) + `（容器 ` + st.Container.Name + `）`
	}
	t.Version = st.Version
	if st.RunMode != servicemgrdata.ModeDocker || st.Config == nil || strings.Compare(t.Container, ``) == 0 {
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
		t.Warning = joinWarnings(t.Warning, nginxIncludeWarningForTarget(t, st.Config.Files))
	}
	// 远程引擎：挂载 Source 为远端主机路径，本机写盘无意义，显式标记不可写
	if t.Remote {
		t.Writable = false
		t.Warning = joinWarnings(t.Warning, `容器运行在远程引擎，面板无法直接写盘，请在引擎所在主机部署面板或改用本机引擎`)
	} else if !t.HostNetwork() {
		t.Warning = joinWarnings(t.Warning, `容器为非 host 网络（`+t.NetworkMode+`），上游/后端地址若填 127.0.0.1 或宿主机地址在容器内不可达，建议改用 host 网络或容器可达地址`)
	}
	return t
}

// HostNetwork 目标容器是否 host 网络（native 视为 true）。
func (t *Target) HostNetwork() bool {
	return t.RunMode != servicemgrdata.ModeDocker || strings.EqualFold(t.NetworkMode, `host`)
}

// joinWarnings 拼接多条探测提示（去空、分号分隔）。
func joinWarnings(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.Compare(strings.TrimSpace(p), ``) != 0 {
			out = append(out, p)
		}
	}
	return strings.Join(out, `；`)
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
