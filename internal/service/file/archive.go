// archive.go 压缩与解压（zip / tar / tar.gz / tar.bz2 / tar.xz）。
//
// 格式选型对齐主流开源实现（1Panel / webmin）：zip 兼容 Windows，
// tar 系列保留 Unix 权限位与符号链接；解压前统一做「路径逃逸」校验。
package file

import (
	"fmt"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// Compress 把若干路径压缩为一个归档文件，返回归档的相对路径。
func (s *Service) Compress(p filedata.CompressParams) (*filedata.TargetResult, error) {
	if len(p.Paths) == 0 {
		return nil, fmt.Errorf(`请选择要压缩的文件或目录`)
	}
	if err := validateName(p.Name); err != nil {
		return nil, err
	}
	format := filedata.NormalizeArchive(p.Format)
	if strings.Compare(format, ``) == 0 {
		format = filedata.ArchiveZip
	}
	if !filedata.IsSupportedArchive(format) {
		return nil, fmt.Errorf(`不支持的压缩格式: %s`, p.Format)
	}
	targetRel := filedata.NormalizePath(p.Target)
	if _, err := s.Resolve(targetRel); err != nil {
		return nil, err
	}
	archiveRel := filedata.JoinPath(targetRel, ensureArchiveExt(strings.TrimSpace(p.Name), format))
	archiveAbs, err := s.ResolveForWrite(archiveRel)
	if err != nil {
		return nil, err
	}
	sources := make([]archiveSource, 0, len(p.Paths))
	for _, item := range p.Paths {
		rel := filedata.NormalizePath(item)
		if strings.Compare(rel, ``) == 0 {
			return nil, fmt.Errorf(`不允许压缩根目录`)
		}
		abs, err := s.Resolve(rel)
		if err != nil {
			return nil, err
		}
		sources = append(sources, archiveSource{Abs: abs, Name: filepath.Base(abs)})
	}
	if err := writeArchive(format, archiveAbs, sources); err != nil {
		return nil, fmt.Errorf(`压缩失败: %v`, err)
	}
	return &filedata.TargetResult{Path: archiveRel, Name: filepath.Base(archiveAbs)}, nil
}

// archiveSource 待压缩的源路径（Name 为归档内的一级目录名）。
type archiveSource struct {
	Abs  string // 源文件/目录的绝对路径
	Name string // 归档内一级目录名（取文件名）
}

// ensureArchiveExt 按格式补全归档扩展名（用户填了别的扩展名时按格式纠正）。
func ensureArchiveExt(name, format string) string {
	lower := strings.ToLower(name)
	suffix := archiveSuffix(format)
	if strings.HasSuffix(lower, suffix) {
		return name
	}
	// 常见误填（如格式选 zip 却叫 a.tar.gz）：直接替换为正确后缀
	for _, other := range []string{`.tar.gz`, `.tgz`, `.tar.bz2`, `.tar.xz`, `.tar`, `.zip`} {
		if strings.HasSuffix(lower, other) {
			return name[:len(name)-len(other)] + suffix
		}
	}
	return name + suffix
}

// archiveSuffix 返回格式对应的扩展名。
func archiveSuffix(format string) string {
	switch filedata.NormalizeArchive(format) {
	case filedata.ArchiveTar:
		return `.tar`
	case filedata.ArchiveGz:
		return `.tar.gz`
	case filedata.ArchiveBz2:
		return `.tar.bz2`
	case filedata.ArchiveXz:
		return `.tar.xz`
	default:
		return `.zip`
	}
}

// ExtractArchive 把归档文件解压到目标绝对路径（校验格式后调 readArchive）。
//
// 入口：service/file 的 Extract（相对路径版）与「文件管理」页面直接解压。
func (s *Service) ExtractArchive(absSource, targetAbs string) error {
	if !isArchiveFile(filepath.Base(absSource)) {
		return fmt.Errorf(`不支持的压缩格式，仅支持 zip / tar / tar.gz / tar.bz2 / tar.xz`)
	}
	format := detectArchiveFormat(filepath.Base(absSource))
	if err := readArchive(format, absSource, targetAbs); err != nil {
		return fmt.Errorf(`解压失败: %v`, err)
	}
	return nil
}

// detectArchiveFormat 由文件名推断压缩格式。
func detectArchiveFormat(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, `.tar.gz`), strings.HasSuffix(lower, `.tgz`):
		return filedata.ArchiveGz
	case strings.HasSuffix(lower, `.tar.bz2`):
		return filedata.ArchiveBz2
	case strings.HasSuffix(lower, `.tar.xz`):
		return filedata.ArchiveXz
	case strings.HasSuffix(lower, `.tar`):
		return filedata.ArchiveTar
	default:
		return filedata.ArchiveZip
	}
}
