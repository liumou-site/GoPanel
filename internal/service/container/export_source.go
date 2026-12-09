// export_source.go 识别容器的「编排来源」，并定位其原始 compose 文件。
//
// 背景（Issue #123 追加需求）：若容器本身就是 `docker compose up -d` 起来的，
// 逐容器反推的 compose 会丢掉编排文件里的注释、变量引用、profiles、锚点等
// 信息，甚至无法等价重建。此时应直接导出**原始编排文件**（整份 yml），
// 而不是把该项目下的每个容器各导出一份。
//
// 识别依据是 compose 自己写入的标签（`compose` 二进制同样依赖这些标签）：
//
//	com.docker.compose.project            项目名
//	com.docker.compose.project.config_files  原始 -f 指定的文件（逗号分隔，可能多份）
//	com.docker.compose.project.working_dir   项目工作目录（docker compose 记录为绝对路径）
//	com.docker.compose.service            服务名
//
// 早期/第三方编排工具（docker-compose v1）只写 project 与 service，
// 这时按「候选工作目录 + 候选文件名」探测，命中则同样优先导出原文。
package container

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
)

// compose 项目标签（与 docker compose 二进制保持一致）。
const (
	composeLabelProject     = `com.docker.compose.project`
	composeLabelService     = `com.docker.compose.service`
	composeLabelConfigFiles = `com.docker.compose.project.config_files`
	composeLabelWorkingDir  = `com.docker.compose.project.working_dir`
	// composeLabelOneoff 一次性容器（docker compose run）：不属于常驻编排，不导出原文。
	composeLabelOneoff = `com.docker.compose.oneoff`
)

// composeFileNameCandidates 探测原始编排文件时的候选文件名（按优先级）。
var composeFileNameCandidates = []string{
	`compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`,
}

// composeSource 一个编排项目的信息。
type composeSource struct {
	// Project compose 项目名（标签值；标签缺失时由容器名回退推导，可能为空）
	Project string
	// WorkingDir 项目工作目录（标签值；缺失时为空）
	WorkingDir string
	// Files 原始编排文件路径（按标签顺序去重，仅保留实际存在的文件）
	Files []string
	// Services 该项目内各容器对应的服务名（容器名 → 服务名）
	Services map[string]string
	// FromCompose 是否由 compose 编排创建（区别于 docker run 单容器）
	FromCompose bool
}

// sourceLabel 取容器标签（大小写不敏感地兜底「compose」「com.docker.compose」两种前缀）。
func sourceLabel(labels map[string]string, key string) string {
	if len(labels) == 0 {
		return ``
	}
	if v := strings.TrimSpace(labels[key]); strings.Compare(v, ``) != 0 {
		return v
	}
	// 部分客户端写的是短前缀 compose.project
	short := strings.TrimPrefix(key, `com.docker.`)
	if v := strings.TrimSpace(labels[short]); strings.Compare(v, ``) != 0 {
		return v
	}
	return ``
}

// containerComposeSource 解析单个容器的编排来源（只看标签，不访问磁盘）。
func containerComposeSource(labels map[string]string) *composeSource {
	src := &composeSource{Services: map[string]string{}, FromCompose: false}
	if len(labels) == 0 {
		return src
	}
	src.Project = sourceLabel(labels, composeLabelProject)
	src.WorkingDir = sourceLabel(labels, composeLabelWorkingDir)
	svc := sourceLabel(labels, composeLabelService)
	// oneoff（compose run 产生的临时容器）不算常驻服务
	if strings.Compare(src.Project, ``) == 0 || strings.Compare(svc, ``) == 0 || isOneoff(labels) {
		return src
	}
	src.FromCompose = true
	return src
}

// isOneoff 判断是否为 docker compose run 产生的一次性容器。
func isOneoff(labels map[string]string) bool {
	v := strings.ToLower(sourceLabel(labels, composeLabelOneoff))
	return strings.Compare(v, `true`) == 0 || strings.Compare(v, `1`) == 0
}

// configFileCandidates 汇总标签里的原始编排文件路径 + 工作目录下的常规文件名。
func configFileCandidates(labels map[string]string, workingDir string) []string {
	out := []string{}
	if raw := sourceLabel(labels, composeLabelConfigFiles); strings.Compare(raw, ``) != 0 {
		for _, item := range strings.Split(raw, `,`) {
			if p := strings.TrimSpace(item); strings.Compare(p, ``) != 0 {
				out = append(out, normalizeComposePath(p))
			}
		}
	}
	if strings.Compare(workingDir, ``) != 0 {
		for _, name := range composeFileNameCandidates {
			out = append(out, normalizeComposePath(filepath.Join(workingDir, name)))
		}
	}
	return dedupeStrings(out)
}

// normalizeComposePath 统一编排候选路径的书写形式（Linux 下恒等）。
// 生产环境（Linux）标签路径本来就是斜杠形式；Windows 开发机上标签路径
// 可能带反斜杠，统一转斜杠可避免同一文件以两种形式重复出现。
func normalizeComposePath(p string) string {
	return filepath.ToSlash(filepath.Clean(p))
}

// resolveComposeSource 解析容器引用的编排项目，并落实可读的原始编排文件。
// 返回的 Files 仅包含**确实存在**的文件；找不到时返回空列表（调用方回退逐容器导出）。
func (s *Service) resolveComposeSource(c *container.InspectResponse) *composeSource {
	if c == nil || c.Config == nil {
		return &composeSource{Services: map[string]string{}}
	}
	src := containerComposeSource(c.Config.Labels)
	if !src.FromCompose {
		return src
	}
	name := strings.TrimPrefix(c.Name, `/`)
	src.Services[name] = sourceLabel(c.Config.Labels, composeLabelService)
	if strings.Compare(src.WorkingDir, ``) == 0 {
		src.WorkingDir = workingDirFromConfigFiles(c.Config.Labels)
	}
	for _, path := range configFileCandidates(c.Config.Labels, src.WorkingDir) {
		if existsRegular(path) {
			src.Files = append(src.Files, path)
		}
	}
	return src
}

// workingDirFromConfigFiles 标签缺 working_dir 时，用编排文件所在目录兜底。
func workingDirFromConfigFiles(labels map[string]string) string {
	raw := sourceLabel(labels, composeLabelConfigFiles)
	if strings.Compare(raw, ``) == 0 {
		return ``
	}
	first := strings.TrimSpace(strings.Split(raw, `,`)[0])
	if strings.Compare(first, ``) == 0 {
		return ``
	}
	return filepath.Dir(first)
}

// existsRegular 判断路径是否为可读的普通文件。
func existsRegular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && info.Mode().IsRegular()
}

// dedupeStrings 去重并保持原顺序。
func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if strings.Compare(v, ``) == 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// projectEnvFiles 返回项目目录下的 .env 文件（存在才返回）。
// compose 的变量插值依赖它，脱离 .env 的编排文件往往无法重建。
func projectEnvFiles(src *composeSource) []string {
	dirs := []string{}
	if strings.Compare(src.WorkingDir, ``) != 0 {
		dirs = append(dirs, src.WorkingDir)
	}
	for _, f := range src.Files {
		dirs = append(dirs, filepath.Dir(f))
	}
	out := []string{}
	for _, dir := range dedupeStrings(dirs) {
		for _, name := range []string{`.env`, `env`} {
			path := filepath.Join(dir, name)
			if existsRegular(path) {
				out = append(out, path)
			}
		}
	}
	sort.Strings(out)
	return dedupeStrings(out)
}
