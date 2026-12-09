// config_path_container.go 容器形态服务的配置 / 站点路径探测。
//
// 服务以 Docker 容器运行时（1Panel / 应用商店安装的 OpenResty 等），配置与站点
// 目录要么只在容器内，要么散落在多个 bind 挂载上（1Panel 甚至把 nginx.conf 按
// **单文件**挂载、conf.d / http.d 按子目录分别挂载），原生候选
// （/usr/local/openresty/... 等）在宿主机上全部落空，还会误命中宿主机另一套
// 同名服务的目录（如宿主机原生 nginx 的 /etc/nginx）。
//
// 这里跟随 servicemgr 的运行方式判定（运行中的匹配容器即容器形态）：
// 服务解析为容器形态时，把容器内约定路径经挂载映射为宿主机路径，作为
// DetectPath 的**优先**候选；原生形态（无容器 / 容器未运行且本机已装）走原有候选。
// 探测结果按 TTL 缓存：EffectivePaths 每次页面请求都会触发，容器探测不能每次打 Docker API。
package configpath

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
)

// 容器内站点(html)目录的约定路径（按服务类型，经挂载映射为宿主机路径）。
// /www 为 1Panel / 宝塔类镜像的站点根挂载点，排最后兜底。
var containerHTMLPaths = map[string][]string{
	ServerKindOpenResty: {`/usr/local/openresty/nginx/html`, `/usr/share/nginx/html`, `/www`},
	ServerKindNginx:     {`/usr/share/nginx/html`, `/usr/local/nginx/html`, `/www`},
	ServerKindCaddy:     {`/usr/share/caddy`, `/srv`, `/data`},
}

// containerProbeTTL 容器路径探测缓存有效期（容器重建可能改变挂载，不宜过长）
const containerProbeTTL = time.Minute

// containerProbe 单服务容器形态探测出的宿主机路径候选
type containerProbe struct {
	configDirs []string // 配置目录候选：主配置映射目录 + 站点目录映射
	htmlDirs   []string // 站点目录候选：容器内 html 约定路径映射
}

// containerProbeEntry 缓存条目（probe 为 nil 表示「确认无容器形态」，同样缓存防止反复打 Docker API）
type containerProbeEntry struct {
	probe    *containerProbe
	expireAt time.Time
}

var containerProbeCache = struct {
	sync.Mutex
	entries map[string]containerProbeEntry
}{entries: map[string]containerProbeEntry{}}

// containerDirCandidates 容器形态下的宿主机路径候选（按路径类型）。
// 服务不是容器形态时返回空切片。
func containerDirCandidates(serverKind, pathKind string) []string {
	probe := cachedContainerProbe(serverKind)
	if probe == nil {
		return nil
	}
	if strings.EqualFold(pathKind, PathKindHTML) {
		return probe.htmlDirs
	}
	return probe.configDirs
}

// cachedContainerProbe 取（带缓存的）容器形态探测结果
func cachedContainerProbe(kind string) *containerProbe {
	containerProbeCache.Lock()
	defer containerProbeCache.Unlock()
	if entry, ok := containerProbeCache.entries[kind]; ok && time.Now().Before(entry.expireAt) {
		return entry.probe
	}
	probe := probeContainerDirs(kind)
	containerProbeCache.entries[kind] = containerProbeEntry{probe: probe, expireAt: time.Now().Add(containerProbeTTL)}
	return probe
}

// resetContainerProbeCache 清空容器探测缓存（配置变更 / 单测注入后调用）
func resetContainerProbeCache() { //nolint:unused // 仅供单元测试使用
	containerProbeCache.Lock()
	containerProbeCache.entries = map[string]containerProbeEntry{}
	containerProbeCache.Unlock()
}

// probeContainerDirs 实际探测：服务为容器形态时把容器内约定路径映射为宿主机路径。
// 运行方式判定复用 servicemgr 的容器感知口径（运行中的匹配容器优先，
// 本机已装时已停止容器不算）。
func probeContainerDirs(kind string) *containerProbe {
	st := servicemgr.Svc.StatusWithSelection(kind, ``)
	if st == nil || !strings.EqualFold(st.RunMode, servicemgrdata.ModeDocker) || st.Config == nil || st.Container == nil {
		return nil
	}
	probe := &containerProbe{}
	for _, f := range st.Config.Files {
		if host := strings.TrimSpace(f.HostPath); strings.Compare(host, ``) != 0 {
			probe.configDirs = appendUniqueDir(probe.configDirs, filepath.Dir(host))
		}
	}
	for _, d := range st.Config.SiteDirs {
		if host := strings.TrimSpace(d.HostPath); strings.Compare(host, ``) != 0 {
			probe.configDirs = appendUniqueDir(probe.configDirs, host)
		}
	}
	for _, logical := range containerHTMLPaths[kind] {
		if host := mountToHost(st.Container.Mounts, logical); strings.Compare(host, ``) != 0 {
			probe.htmlDirs = appendUniqueDir(probe.htmlDirs, host)
		}
	}
	if len(probe.configDirs) == 0 && len(probe.htmlDirs) == 0 {
		return nil
	}
	return probe
}

// mountToHost 把容器内路径按挂载映射为宿主机路径（最长 Destination 优先）。
// 与 servicemgr 的 mapToHostPath 同口径：bind / volume、子路径按前缀拼接。
func mountToHost(mounts []servicemgrdata.MountInfo, logicalPath string) string {
	best := -1
	for i := range mounts {
		m := &mounts[i]
		if (strings.Compare(m.Type, `bind`) != 0 && strings.Compare(m.Type, `volume`) != 0) || strings.Compare(m.Source, ``) == 0 {
			continue
		}
		if servicemgrdata.PathWithinMount(logicalPath, m.Destination) &&
			(best < 0 || len(m.Destination) > len(mounts[best].Destination)) {
			best = i
		}
	}
	if best < 0 {
		return ``
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(logicalPath, mounts[best].Destination), `/`)
	if strings.Compare(rel, ``) == 0 {
		return strings.TrimSuffix(mounts[best].Source, `/`)
	}
	return strings.TrimSuffix(mounts[best].Source, `/`) + `/` + rel
}

// appendUniqueDir 追加去重后的目录候选
func appendUniqueDir(dirs []string, dir string) []string {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if strings.Compare(dir, ``) == 0 || strings.Compare(dir, `.`) == 0 || strings.Compare(dir, `/`) == 0 {
		return dirs
	}
	for _, existing := range dirs {
		if strings.Compare(existing, dir) == 0 {
			return dirs
		}
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return dirs
	}
	return append(dirs, dir)
}
