package servicemgr

// config.go 服务配置探测：原生模式与容器模式统一入口。
//
// 总览只收集「路径、宿主机映射、可用性、站点数据」，不内嵌文件全文；
// 文件内容由 ReadConfigFile 按需读取（挂载映射 → 宿主机文件系统 → Docker API 兜底）。

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

const (
	// maxConfigBytes 单次下发的配置内容上限（超出截断）
	maxConfigBytes = 64 * 1024
	// maxSiteParseFiles 站点解析最多读取的片段文件数
	maxSiteParseFiles = 30
)

// detectConfig 探测服务运行方式并返回容器信息与配置总览。
// preferNative=true（本机已装二进制/unit）时，仅运行中的容器才判定为容器模式，
// 避免把无关的已停止容器误判为实际运行方式。
// preferredID 为多实例手动选择的容器 ID（空或未命中回退默认选择：host 网络优先）。
func (s *Service) detectConfig(entry *servicemgrdata.Entry, items []container.Summary,
	preferNative bool, preferredID string) (
	servicemgrdata.RunMode, *servicemgrdata.ContainerInfo, *servicemgrdata.ConfigInfo,
) {
	matched := selectContainer(matchContainers(items, entry.ImageHints), preferredID)
	if matched != nil && (strings.Compare(string(matched.State), `running`) == 0 || !preferNative) {
		info := containerInfoOf(matched)
		cfg := s.dockerConfig(entry, matched)
		return servicemgrdata.ModeDocker, info, cfg
	}
	return servicemgrdata.ModeNative, nil, s.nativeConfig(entry)
}

// dockerConfig 容器模式配置探测。
func (s *Service) dockerConfig(entry *servicemgrdata.Entry, c *container.Summary) *servicemgrdata.ConfigInfo {
	cfg := &servicemgrdata.ConfigInfo{
		Mode:     servicemgrdata.ModeDocker,
		Files:    []servicemgrdata.ConfigFile{},
		SiteDirs: []servicemgrdata.ConfigDir{},
		Sites:    []servicemgrdata.SiteInfo{},
	}
	for _, spec := range entry.ConfigFiles {
		hostPath, via := mapToHostPath(spec.Path, c.Mounts)
		readVia := servicemgrdata.ReadViaDockerAPI
		available := false
		if strings.Compare(hostPath, ``) != 0 {
			readVia = via
			if _, err := os.Stat(s.hostReadablePath(hostPath)); err == nil {
				available = true
			}
		}
		cfg.Files = append(cfg.Files, servicemgrdata.ConfigFile{
			Path: spec.Path, HostPath: hostPath, Description: spec.Description,
			Available: available, ReadVia: readVia,
		})
	}
	for _, dir := range entry.SiteDirs {
		cfg.SiteDirs = append(cfg.SiteDirs, s.dockerDir(dir, c))
	}
	cfg.Sites = s.parseDockerSites(entry, c, cfg)
	return cfg
}

// dockerDir 容器模式站点目录探测（宿主机映射优先，Docker API 兜底）。
func (s *Service) dockerDir(dir string, c *container.Summary) servicemgrdata.ConfigDir {
	info := servicemgrdata.ConfigDir{Path: dir, Files: []string{}}
	hostPath, _ := mapToHostPath(dir, c.Mounts)
	info.HostPath = hostPath
	if strings.Compare(hostPath, ``) != 0 {
		info.Files = listConfNames(s.hostReadablePath(hostPath))
	}
	if len(info.Files) == 0 {
		names, err := s.listViaDockerAPI(c.ID, dir)
		if err != nil {
			// 两条链路都失败时目录表现为空，debug 留痕区分「空目录」与「读不到」
			logger.Debug(`站点配置目录经 Docker API 读取失败`,
				zap.String(`container`, c.ID), zap.String(`dir`, dir), zap.Error(err))
		}
		info.Files = names
	}
	return info
}

// nativeConfig 原生模式配置探测。
func (s *Service) nativeConfig(entry *servicemgrdata.Entry) *servicemgrdata.ConfigInfo {
	cfg := &servicemgrdata.ConfigInfo{
		Mode:     servicemgrdata.ModeNative,
		Files:    []servicemgrdata.ConfigFile{},
		SiteDirs: []servicemgrdata.ConfigDir{},
		Sites:    []servicemgrdata.SiteInfo{},
	}
	for _, spec := range entry.ConfigFiles {
		hostPath := s.hostReadablePath(globResolve(spec.Path))
		_, err := os.Stat(hostPath)
		cfg.Files = append(cfg.Files, servicemgrdata.ConfigFile{
			Path: spec.Path, HostPath: hostPath, Description: spec.Description,
			Available: err == nil, ReadVia: servicemgrdata.ReadViaNative,
		})
	}
	for _, dir := range entry.SiteDirs {
		cfg.SiteDirs = append(cfg.SiteDirs, servicemgrdata.ConfigDir{
			Path: dir, HostPath: dir, Files: listConfNames(s.hostReadablePath(dir)),
		})
	}
	cfg.Sites = s.parseNativeSites(entry, cfg)
	return cfg
}

// globResolve 解析带 * 通配的路径：命中首个匹配；无通配或不匹配时原样返回。
func globResolve(path string) string {
	if !strings.Contains(path, `*`) {
		return path
	}
	if matches, err := filepath.Glob(path); err == nil && len(matches) > 0 {
		sort.Strings(matches)
		return matches[0]
	}
	return path
}

// ReadConfigFile 按需读取配置文件内容（路径白名单校验，防任意文件读取）。
// containerID 为多实例手动选择的容器 ID（空或未命中回退默认选择）。
func (s *Service) ReadConfigFile(name, logicalPath, containerID string) (*servicemgrdata.FileContent, error) {
	entry := findEntry(name)
	if entry == nil {
		return nil, ErrNotFound
	}
	logicalPath = filepath.Clean(strings.TrimSpace(logicalPath))
	if !entry.AllowsPath(logicalPath) {
		return nil, ErrInvalidInput
	}
	data, hostPath, via, err := s.readEntryFile(entry, logicalPath, containerID)
	if err != nil {
		return nil, err
	}
	out := &servicemgrdata.FileContent{Path: logicalPath, HostPath: hostPath, ReadVia: via}
	if len(data) > maxConfigBytes {
		out.Truncated = true
		data = data[:maxConfigBytes]
	}
	out.Content = string(data)
	return out, nil
}

// readEntryFile 按当前运行方式读取逻辑文件（容器：挂载→Docker API；原生：直接读）。
// containerID 指定多实例场景下的目标容器（空或未命中回退默认选择）。
func (s *Service) readEntryFile(entry *servicemgrdata.Entry, logicalPath, containerID string) (
	[]byte, string, servicemgrdata.ReadVia, error,
) {
	items := s.listAllContainers()
	if matched := selectContainer(matchContainers(items, entry.ImageHints), containerID); matched != nil {
		return s.readDockerFile(matched, logicalPath)
	}
	data, err := os.ReadFile(s.hostReadablePath(logicalPath))
	if err != nil {
		return nil, ``, ``, err
	}
	return data, logicalPath, servicemgrdata.ReadViaNative, nil
}

// readDockerFile 容器模式读取：宿主机映射文件优先，Docker API 兜底。
func (s *Service) readDockerFile(c *container.Summary, logicalPath string) (
	[]byte, string, servicemgrdata.ReadVia, error,
) {
	hostPath, via := mapToHostPath(logicalPath, c.Mounts)
	if strings.Compare(hostPath, ``) != 0 {
		if data, err := os.ReadFile(s.hostReadablePath(hostPath)); err == nil {
			return data, hostPath, via, nil
		}
	}
	data, err := s.readViaDockerAPI(c.ID, logicalPath)
	if err != nil {
		return nil, hostPath, ``, err
	}
	return data, hostPath, servicemgrdata.ReadViaDockerAPI, nil
}

// siteConfSuffixes 站点配置文件后缀：nginx 系为 .conf，caddy 为 .caddyfile / .caddy；
// .disabled 为面板停用后改名后缀（停用的站点仍应可见，供用户识别与恢复）。
var siteConfSuffixes = []string{`.conf`, `.caddyfile`, `.caddy`, `.disabled`}

// listConfNames 列出目录下的站点配置普通文件名（排序）。覆盖 nginx 与 caddy 两套
// 命名（caddy 片段为 *.caddyfile），并含停用后的 *.disabled 文件。
func listConfNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		// 目录不可读时返回空（探测语义），debug 留痕区分空目录与读取失败
		logger.Debug(`站点配置目录读取失败`, zap.String(`dir`, dir), zap.Error(err))
		return []string{}
	}
	out := []string{}
	for _, e := range entries {
		if e.IsDir() || !hasSiteConfSuffix(e.Name()) {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// hasSiteConfSuffix 文件名是否带站点配置后缀。
func hasSiteConfSuffix(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range siteConfSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}
