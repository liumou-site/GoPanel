// extract.go 解压入口：解析路径、派生默认解压目录。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// Extract 解压指定归档到目标目录（target 为空时解压到归档同级同名目录）。
// 每个条目落盘前经配置文件写保护校验（见 archive_read.go / guard.go）。
func (s *Service) Extract(relSource, target string) (*filedata.TargetResult, error) {
	rel := filedata.NormalizePath(relSource)
	if strings.Compare(rel, ``) == 0 {
		return nil, fmt.Errorf(`请指定压缩包路径`)
	}
	absSource, err := s.Resolve(rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absSource)
	if err != nil {
		return nil, fmt.Errorf(`压缩包不存在: %s`, displayPath(rel))
	}
	if info.IsDir() {
		return nil, fmt.Errorf(`%s 是目录，不是压缩包`, displayPath(rel))
	}
	targetRel := filedata.NormalizePath(target)
	if strings.Compare(targetRel, ``) == 0 {
		targetRel = defaultExtractTarget(rel)
	}
	targetAbs, err := s.Resolve(targetRel)
	if err != nil {
		return nil, err
	}
	if err := s.ExtractArchive(absSource, targetAbs); err != nil {
		return nil, err
	}
	return &filedata.TargetResult{Path: targetRel, Name: filepath.Base(targetAbs)}, nil
}

// defaultExtractTarget 默认解压目录：归档同级的「去掉扩展名」目录。
func defaultExtractTarget(rel string) string {
	parent := filedata.ParentPath(rel)
	name := filepath.Base(rel)
	for _, suffix := range []string{`.tar.gz`, `.tar.bz2`, `.tar.xz`, `.tgz`, `.tar`, `.zip`} {
		if strings.HasSuffix(strings.ToLower(name), suffix) {
			name = name[:len(name)-len(suffix)]
			break
		}
	}
	if strings.Compare(name, ``) == 0 {
		name = `extract`
	}
	return filedata.JoinPath(parent, name)
}
