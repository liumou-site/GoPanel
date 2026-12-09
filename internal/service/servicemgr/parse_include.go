// parse_include.go nginx 配置内容的读取（从 parse.go 拆出以控制单文件行数）：
// 主配置 / 站点片段按运行方式读取，server 块 include 的片段
// （1Panel 反代布局）native 按宿主机路径 glob，docker 经挂载映射为
// 宿主机路径，未挂载回退 Docker API。
package servicemgr

import (
	"os"
	"path/filepath"
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
)

// nativeIncludeReader 原生模式 include 片段读取器：
// 绝对模式按宿主机路径 glob（相对模式以来源文件所在目录为基准），
// 未命中时再按站点目录的逻辑路径映射兜底（处理来自容器视角的路径写法）。
func (s *Service) nativeIncludeReader(cfg *servicemgrdata.ConfigInfo) nginxIncludeReader {
	return func(sourceFile, pattern string) []nginxSnippet {
		candidates := []string{pattern}
		if !filepath.IsAbs(pattern) {
			candidates = []string{filepath.Join(filepath.Dir(sourceFile), pattern)}
		} else if host := logicalToSiteHost(cfg, pattern); strings.Compare(host, ``) != 0 {
			candidates = append(candidates, host)
		}
		for _, candidate := range candidates {
			snippets, ok := readHostSnippets(s.hostReadablePath(candidate))
			if ok {
				return snippets
			}
		}
		return nil
	}
}

// dockerIncludeReader 容器模式 include 片段读取器：
// 容器内逻辑 glob 优先经挂载映射为宿主机路径后读取，
// 未挂载或未命中时回退 Docker API（列目录 + 匹配 + 逐个读）。
func (s *Service) dockerIncludeReader(c *container.Summary) nginxIncludeReader {
	return func(sourceFile, pattern string) []nginxSnippet {
		if host, _ := mapToHostPath(pattern, c.Mounts); strings.Compare(host, ``) != 0 {
			if snippets, ok := readHostSnippets(host); ok {
				return snippets
			}
		}
		dir, base := filepath.Split(pattern)
		names, err := s.listViaDockerAPI(c.ID, filepath.Clean(`/`+dir))
		if err != nil {
			return nil
		}
		out := []nginxSnippet{}
		for _, name := range names {
			if ok, _ := filepath.Match(base, name); !ok {
				continue
			}
			data, err := s.readViaDockerAPI(c.ID, filepath.ToSlash(filepath.Join(dir, name)))
			if err != nil {
				continue
			}
			out = append(out, nginxSnippet{path: filepath.ToSlash(filepath.Join(dir, name)), content: string(data)})
			if len(out) >= maxIncludeSnippets {
				break
			}
		}
		return out
	}
}

// readHostSnippets 按宿主机 glob 读取片段文件（命中目录或无匹配返回 ok=false）。
func readHostSnippets(glob string) ([]nginxSnippet, bool) {
	matches, err := filepath.Glob(glob)
	if err != nil || len(matches) == 0 {
		return nil, false
	}
	out := []nginxSnippet{}
	for _, match := range matches {
		if len(out) >= maxIncludeSnippets {
			break
		}
		info, err := os.Stat(match)
		if err != nil || info.IsDir() {
			continue
		}
		// #nosec G304 -- match 来自本服务配置目录内 include 指令 glob 展开结果
		data, err := os.ReadFile(match)
		if err != nil {
			continue
		}
		out = append(out, nginxSnippet{path: match, content: string(data)})
	}
	return out, len(out) > 0
}

// logicalToSiteHost 把站点目录内的逻辑路径映射为宿主机路径（未命中返回空）。
func logicalToSiteHost(cfg *servicemgrdata.ConfigInfo, logical string) string {
	for _, d := range cfg.SiteDirs {
		if strings.Compare(d.Path, ``) != 0 && strings.HasPrefix(logical, d.Path+`/`) {
			return filepath.Join(d.HostPath, strings.TrimPrefix(logical, d.Path+`/`))
		}
	}
	return ``
}

// nativeMainContent 读取原生模式首个可用主配置。
func (s *Service) nativeMainContent(cfg *servicemgrdata.ConfigInfo) (string, string) {
	for _, f := range cfg.Files {
		if !f.Available {
			continue
		}
		data, err := os.ReadFile(s.hostReadablePath(f.Path))
		if err == nil {
			return string(data), f.Path
		}
	}
	return ``, ``
}

// dockerMainContent 读取容器模式主配置（宿主机映射优先，Docker API 兜底）。
func (s *Service) dockerMainContent(c *container.Summary,
	cfg *servicemgrdata.ConfigInfo) (string, string) {
	for _, f := range cfg.Files {
		if strings.Compare(f.HostPath, ``) != 0 {
			if data, err := os.ReadFile(s.hostReadablePath(f.HostPath)); err == nil {
				return string(data), f.Path
			}
		}
		if data, err := s.readViaDockerAPI(c.ID, f.Path); err == nil {
			return string(data), f.Path
		}
	}
	return ``, ``
}

// nativeFragments 读取原生模式站点目录片段并解析。
func (s *Service) nativeFragments(cfg *servicemgrdata.ConfigInfo, read nginxIncludeReader) []servicemgrdata.SiteInfo {
	out := []servicemgrdata.SiteInfo{}
	count := 0
	for _, d := range cfg.SiteDirs {
		for _, name := range d.Files {
			if count >= maxSiteParseFiles {
				return out
			}
			if strings.HasSuffix(name, `.disabled`) {
				continue // 停用站点已下线，不作为生效站点解析
			}
			logical := d.Path + `/` + name
			data, err := os.ReadFile(s.hostReadablePath(logical))
			if err != nil {
				continue
			}
			out = append(out, parseNginxSitesWithIncludes(string(data), logical, read)...)
			count++
		}
	}
	return out
}

// dockerFragments 读取容器模式站点目录片段并解析。
func (s *Service) dockerFragments(c *container.Summary,
	cfg *servicemgrdata.ConfigInfo, read nginxIncludeReader) []servicemgrdata.SiteInfo {
	out := []servicemgrdata.SiteInfo{}
	count := 0
	for _, d := range cfg.SiteDirs {
		for _, name := range d.Files {
			if count >= maxSiteParseFiles {
				return out
			}
			if strings.HasSuffix(name, `.disabled`) {
				continue // 停用站点已下线，不作为生效站点解析
			}
			logical := d.Path + `/` + name
			data, _, _, err := s.readDockerFile(c, logical)
			if err != nil {
				continue
			}
			out = append(out, parseNginxSitesWithIncludes(string(data), logical, read)...)
			count++
		}
	}
	return out
}
