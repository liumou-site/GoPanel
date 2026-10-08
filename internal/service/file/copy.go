// copy.go 递归复制实现：文件 / 目录 / 符号链接，保留权限位。
//
// 与 operate.go 的分工：operate.go 负责批量编排与业务校验，
// 本文件只做文件系统层面的逐条复制（供复制 / 移动、跨设备回退复用）。
package file

import (
	"io"
	"os"
	"path/filepath"
)

// copyTree 递归复制文件 / 目录（保留权限位；符号链接原样复制不跟随）。
func copyTree(src, dst string) string {
	if err := copyEntry(src, dst); err != nil {
		return err.Error()
	}
	return ``
}

// copyEntry 复制单个条目（目录递归）。
func copyEntry(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(link, dst)
	case info.IsDir():
		return copyDir(src, dst, info)
	default:
		return copyFile(src, dst, info)
	}
}

// copyDir 递归复制目录。
func copyDir(src, dst string, info os.FileInfo) error {
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	items, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := copyEntry(filepath.Join(src, item.Name()), filepath.Join(dst, item.Name())); err != nil {
			return err
		}
	}
	return nil
}

// copyFile 复制普通文件（保留权限位）。
func copyFile(src, dst string, info os.FileInfo) error {
	// #nosec G304 -- src 已经过 Resolve 白名单校验
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	// #nosec G304 -- dst 已经过 ResolveForWrite 白名单与写保护校验
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
