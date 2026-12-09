// chmod.go 权限修改：八进制权限解析与递归应用。
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// Chmod 批量修改权限（mode 为八进制文本，如 755；Recursive 时目录递归）。
func (s *Service) Chmod(p filedata.ChmodParams) (*filedata.BatchResult, error) {
	mode, err := parseMode(p.Mode)
	if err != nil {
		return nil, err
	}
	out := &filedata.BatchResult{Succeeded: []string{}, Failed: []string{}}
	for _, item := range p.Paths {
		rel := filedata.CleanRel(item)
		abs, err := s.ResolveForWrite(rel)
		if err != nil {
			out.Failed = append(out.Failed, rel+`: `+err.Error())
			continue
		}
		if err := applyMode(abs, mode, p.Recursive); err != nil {
			out.Failed = append(out.Failed, rel+`: `+err.Error())
			continue
		}
		out.Succeeded = append(out.Succeeded, rel)
	}
	return out, nil
}

// applyMode 应用权限（recursive 时对目录内所有条目递归生效）。
func applyMode(path string, mode os.FileMode, recursive bool) error {
	if err := os.Chmod(path, mode); err != nil {
		return err
	}
	if !recursive {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return err
	}
	return filepath.Walk(path, func(child string, childInfo os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.Compare(child, path) == 0 {
			return nil
		}
		if childInfo.Mode()&os.ModeSymlink != 0 {
			return nil // 不跟随符号链接，避免改到链接目标
		}
		// #nosec G122 -- 上一行已显式跳过符号链接条目，不跟随到目标目录之外
		return os.Chmod(child, mode)
	})
}

// parseMode 解析八进制权限串（支持 644 / 0644 / 0755 写法，范围 000-777）。
func parseMode(raw string) (os.FileMode, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(raw), 8, 32)
	if err != nil || value > 0o7777 {
		return 0, fmt.Errorf(`权限值非法: %s（应为八进制，如 755）`, raw)
	}
	return os.FileMode(value), nil
}
