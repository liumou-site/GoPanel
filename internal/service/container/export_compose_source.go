// export_compose_source.go 编排来源容器的导出：直接产出原始 compose 文件与项目归档。
//
// 与 export_compose.go（逐容器反推）的分工：
//   - 容器带 compose 项目标签且原始文件可读 → 走本文件，导出**完整原始 yml**；
//   - 否则（docker run 创建的容器、编排文件已删除）→ 回退逐容器反推。
package container

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/types/container"
	"go.uber.org/zap"
)

// maxComposeFileBytes 单个编排文件读取上限（防止误读超大文件撑爆内存）。
const maxComposeFileBytes = 4 << 20

// composeSourceExport 编排来源的导出结果（单文件文本，用于单容器导出）。
type composeSourceExport struct {
	FileName string   // 建议文件名（项目基础名 + .yml）
	Content  []byte   // 导出的编排文件字节内容（含文件头注释）
	Warnings []string // 导出过程中的逐条告警
}

// sourceFiles 返回项目内需要打包的编排相关文件明细：原始编排文件 + .env。
func sourceFiles(src *composeSource) []string {
	files := []string{}
	files = append(files, src.Files...)
	files = append(files, projectEnvFiles(src)...)
	return dedupeStrings(files)
}

// readComposeSourceFile 读取编排文件内容（限制大小，读取失败只告警不中断）。
func readComposeSourceFile(path string, warnings *[]string) ([]byte, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		*warnings = append(*warnings, fmt.Sprintf(`编排文件 %s 不存在或不可读，已跳过该文件`, path))
		return nil, false
	}
	if info.Size() > maxComposeFileBytes {
		*warnings = append(*warnings, fmt.Sprintf(
			`编排文件 %s 超过 %d MiB，已改为逐容器反推导出`, path, maxComposeFileBytes>>20))
		return nil, false
	}
	// #nosec G304 -- 路径为编排项目目录内导出出的 compose 文件
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Error(`读取编排文件失败`, zap.String(`file`, path), zap.Error(err))
		*warnings = append(*warnings, fmt.Sprintf(`编排文件 %s 读取失败: %v`, path, err))
		return nil, false
	}
	return data, true
}

// exportFromComposeSource 单容器导出：容器来自编排时返回完整原始编排文件。
// 多文件编排（-f a.yml -f b.yml）合并为一份输出，并标注每段的来源文件。
func (s *Service) exportFromComposeSource(c *container.InspectResponse) (*composeSourceExport, bool) {
	src := s.resolveComposeSource(c)
	if !src.FromCompose || len(src.Files) == 0 {
		return nil, false
	}
	warnings := []string{}
	content, ok := mergeComposeFiles(src.Files, &warnings)
	if !ok {
		return nil, false
	}
	fileName := sourceArchiveBase(src) + `.yml`
	warnings = append(warnings,
		`该容器由 compose 编排创建，已导出原始编排文件（含全部服务），而非仅该容器的反推配置`)
	if len(src.Files) > 1 {
		warnings = append(warnings, fmt.Sprintf(
			`编排由 %d 个文件叠加（%s），已按顺序合并输出`,
			len(src.Files), strings.Join(src.Files, `, `)))
	}
	if envs := projectEnvFiles(src); len(envs) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			`编排依赖变量文件 %s，恢复时需一并提供（全量导出已包含）`, strings.Join(envs, `, `)))
	}
	if strings.Compare(src.WorkingDir, ``) != 0 {
		warnings = append(warnings, fmt.Sprintf(
			`原始工作目录 %s，编排文件内的相对路径均相对于该目录`, src.WorkingDir))
	}
	head := []byte(sourceHeader(src))
	return &composeSourceExport{
		FileName: fileName,
		Content:  append(head, content...),
		Warnings: warnings,
	}, true
}

// mergeComposeFiles 按顺序合并多个编排文件（多文件时插入来源分隔注释）。
func mergeComposeFiles(files []string, warnings *[]string) ([]byte, bool) {
	parts := make([][]byte, 0, len(files))
	for _, path := range files {
		data, ok := readComposeSourceFile(path, warnings)
		if !ok {
			continue
		}
		parts = append(parts, data)
	}
	if len(parts) == 0 {
		return nil, false
	}
	if len(parts) == 1 {
		return parts[0], true
	}
	out := []byte{}
	for i, path := range files {
		idx := indexOfPart(files, path, i)
		if idx >= len(parts) {
			continue
		}
		out = append(out, []byte(fmt.Sprintf("# ---- 来源文件 %d/%d: %s ----\n", i+1, len(parts), path))...)
		out = append(out, parts[idx]...)
		if len(parts[idx]) > 0 && parts[idx][len(parts[idx])-1] != '\n' {
			out = append(out, '\n')
		}
	}
	return out, true
}

// indexOfPart 计算原始文件列表下标（读取失败的文件已被跳过，需重新对齐）。
func indexOfPart(files []string, path string, fallback int) int {
	for i, f := range files {
		if strings.Compare(f, path) == 0 {
			return i
		}
	}
	return fallback
}

// sourceHeader 生成导出文件头注释，说明来源与恢复方式。
func sourceHeader(src *composeSource) string {
	var sb strings.Builder
	sb.WriteString("# 由 GoPanel 容器管理导出（原始编排文件，未做任何改写）\n")
	if strings.Compare(src.Project, ``) != 0 {
		sb.WriteString(`# compose 项目: ` + src.Project + "\n")
	}
	if strings.Compare(src.WorkingDir, ``) != 0 {
		sb.WriteString(`# 项目工作目录: ` + src.WorkingDir + "\n")
	}
	if len(src.Files) > 0 {
		sb.WriteString(`# 原始文件: ` + strings.Join(src.Files, `, `) + "\n")
	}
	sb.WriteString("# 恢复方式: 将本文件与 .env 放到同一目录后执行 docker compose up -d\n")
	return sb.String()
}

// sourceArchiveBase 生成归档/文件基础名（项目名优先，非法字符做安全化）。
func sourceArchiveBase(src *composeSource) string {
	base := src.Project
	if strings.Compare(base, ``) == 0 {
		base = `gopanel-compose`
	}
	if len(src.Files) > 0 {
		if fileBase := stripYAMLName(filepath.Base(src.Files[0])); strings.Compare(fileBase, ``) != 0 {
			base = src.Project + `-` + fileBase
		}
	}
	return sanitizeServiceKey(base)
}

// ComposeProjectStat 单个编排项目在全量导出中的统计。
type ComposeProjectStat struct {
	Project string   `json:"project"` // 项目名
	Files   []string `json:"files"`   // 该项目导出的文件路径列表
	Count   int      `json:"count"`   // 项目内容器数
}

// writeComposeProjectEntry 把整个编排项目（原始 yml + .env）写入 ZIP 的一个目录。
// 返回该项目内已覆盖的容器名列表；readOK=false 表示原文不可读，需回退逐容器导出。
func writeComposeProjectEntry(
	zw *zip.Writer, src *composeSource, containers []*container.InspectResponse,
	result *FullExportResult,
) (covered []string, readOK bool) {
	files := sourceFiles(src)
	if len(src.Files) == 0 || len(files) == 0 {
		return nil, false
	}
	warnings := []string{}
	dir := `compose/` + sanitizeServiceKey(projectDirName(src))
	written := []string{}
	hasCompose := false
	for _, path := range files {
		base := filepath.Base(path)
		if !strings.HasSuffix(strings.ToLower(base), `.yml`) &&
			!strings.HasSuffix(strings.ToLower(base), `.yaml`) {
			// .env 等变量文件：重命名时保留原名即可
			data, ok := readComposeSourceFile(path, &warnings)
			if !ok {
				continue
			}
			if err := writeZipFile(zw, dir+`/`+base, data); err != nil {
				warnings = append(warnings, err.Error())
				continue
			}
			written = append(written, dir+`/`+base)
			continue
		}
		if _, ok := readComposeSourceFile(path, &warnings); ok {
			hasCompose = true
		}
	}
	merged, ok := mergeComposeFiles(src.Files, &warnings)
	if !ok || !hasCompose {
		return nil, false
	}
	if err := writeZipFile(zw, dir+`/`+sourceArchiveBase(src)+`.yml`, append([]byte(sourceHeader(src)), merged...)); err != nil {
		warnings = append(warnings, err.Error())
	}
	written = append(written, dir+`/`+sourceArchiveBase(src)+`.yml`)
	for _, c := range containers {
		covered = append(covered, strings.TrimPrefix(c.Name, `/`))
	}
	if len(src.Files) > 1 {
		warnings = append(warnings, fmt.Sprintf(
			`编排由 %d 个文件叠加，已合并为一份输出（原文件见注释标注）`, len(src.Files)))
	}
	result.Files = append(result.Files, written...)
	result.Warnings = append(result.Warnings, prefixWarnings(`project:`+src.Project, warnings)...)
	_ = sort.Strings
	return covered, true
}

// projectDirName 项目目录名（项目名缺失时用首个编排文件名）。
func projectDirName(src *composeSource) string {
	if strings.Compare(src.Project, ``) != 0 {
		return src.Project
	}
	if len(src.Files) > 0 {
		return stripYAMLName(filepath.Base(src.Files[0]))
	}
	return `gopanel-compose`
}
