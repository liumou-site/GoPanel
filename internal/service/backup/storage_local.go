// storage_local.go 本地磁盘存储实现：副本写入 + 临时文件原子 rename。
package backup

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// localStorage 本地存储：key 即 root 下的相对路径。
type localStorage struct {
	root string
}

// trimSlash 去除首尾空白与路径分隔符。
func trimSlash(p string) string {
	return strings.Trim(strings.TrimSpace(p), `/\`)
}

// full key → 绝对路径。
func (s *localStorage) full(key string) string {
	return filepath.Join(s.root, filepath.FromSlash(key))
}

// Put 复制本地文件到目标 key（先写临时文件再 rename，避免半成品）。
func (s *localStorage) Put(_ context.Context, localPath, key string) error {
	dst := s.full(key)
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	src, err := os.Open(localPath) // #nosec G304 -- 路径由服务层白名单校验产生
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // #nosec G307 -- 读文件，关闭失败不影响正确性
	tmp := dst + `.part`
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- 同上
	if err != nil {
		return err
	}
	_ = out.Chmod(0o600)
	if _, err = io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// Get 复制 key 到本地目标路径。
func (s *localStorage) Get(_ context.Context, key, localPath string) error {
	return copyFile(s.full(key), localPath)
}

// Delete 删除 key 对应文件。
func (s *localStorage) Delete(_ context.Context, key string) error {
	err := os.Remove(s.full(key))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Exists 判断文件是否存在。
func (s *localStorage) Exists(_ context.Context, key string) (bool, error) {
	_, err := os.Stat(s.full(key))
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// Size 查询文件大小。
func (s *localStorage) Size(_ context.Context, key string) (int64, error) {
	info, err := os.Stat(s.full(key))
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// Probe 本地账号连通性：根目录可写。
func (s *localStorage) Probe(_ context.Context) error {
	return os.MkdirAll(s.root, 0o750)
}

// copyFile 文件复制（目标已存在则覆盖，经临时文件保证原子性）。
func copyFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath) // #nosec G304 -- 路径由服务层校验产生
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // #nosec G307 -- 读文件，关闭失败不影响正确性
	if err = os.MkdirAll(filepath.Dir(dstPath), 0o750); err != nil {
		return err
	}
	tmp := dstPath + `.part`
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- 同上
	if err != nil {
		return err
	}
	_ = out.Chmod(0o600)
	if _, err = io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dstPath)
}
