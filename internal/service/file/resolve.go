// resolve.go 下载 / 打包场景的路径解析：一次性把相对路径翻译为绝对路径。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// Resolved 已解析的路径（相对 + 绝对）。
type Resolved struct {
	Rel string // 相对根目录路径
	Abs string // 绝对路径
}

// ResolveFile 解析「必须是普通文件」的相对路径（下载接口使用）。
func (s *Service) ResolveFile(rel string) (string, error) {
	clean := filedata.NormalizePath(rel)
	if strings.Compare(clean, ``) == 0 {
		return ``, fmt.Errorf(`请指定文件路径`)
	}
	abs, err := s.Resolve(clean)
	if err != nil {
		return ``, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return ``, fmt.Errorf(`文件不存在: %s`, displayPath(clean))
	}
	if info.IsDir() {
		return ``, fmt.Errorf(`%s 是目录，请使用打包下载`, displayPath(clean))
	}
	return abs, nil
}

// ResolveMany 批量解析路径（打包下载使用，全部必须存在）。
func (s *Service) ResolveMany(paths []string) ([]Resolved, error) {
	out := make([]Resolved, 0, len(paths))
	for _, item := range paths {
		clean := filedata.NormalizePath(item)
		abs, err := s.Resolve(clean)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, fmt.Errorf(`路径不存在: %s`, displayPath(clean))
		}
		name := clean
		if strings.Compare(name, ``) == 0 {
			name = filepath.Base(abs)
		}
		out = append(out, Resolved{Rel: name, Abs: abs})
	}
	return out, nil
}
