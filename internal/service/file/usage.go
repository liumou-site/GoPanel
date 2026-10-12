// usage.go 目录 / 文件容量统计（对应 1Panel 的「计算大小」）。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	filedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/file"
)

// Usage 递归统计指定路径的字节数、文件数与目录数。
func (s *Service) Usage(rel string) (*filedata.DiskUsage, error) {
	clean := filedata.CleanRel(rel)
	abs, err := s.Resolve(clean)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf(`路径不存在: %v`, err)
	}
	start := time.Now()
	out := &filedata.DiskUsage{Path: clean, AbsPath: abs}
	if !info.IsDir() {
		out.Bytes = info.Size()
		out.FileCount = 1
		out.Elapsed = time.Since(start).Milliseconds()
		return out, nil
	}
	err = filepath.Walk(abs, func(_ string, childInfo os.FileInfo, err error) error {
		if err != nil {
			return nil // 单个条目不可读不阻断整体统计
		}
		if childInfo.Mode()&os.ModeSymlink != 0 {
			return nil // 不跟随符号链接，避免循环
		}
		if childInfo.IsDir() {
			out.DirCount++
			return nil
		}
		out.FileCount++
		out.Bytes += childInfo.Size()
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf(`统计失败: %v`, err)
	}
	out.Elapsed = time.Since(start).Milliseconds()
	return out, nil
}
