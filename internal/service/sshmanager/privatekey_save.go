// privatekey_save.go 私钥文件的原子落盘（写临时文件 → 改权限属主 → rename）。
// 与 privatekey.go 分离仅为控制单文件行数（门禁上限 250 行）。
package sshmanager

import (
	"fmt"
	"os"
	"path/filepath"
)

// saveKeyFileParams 密钥落盘参数。
type saveKeyFileParams struct {
	Path string      // 目标路径
	Data []byte      // 写入内容
	Mode os.FileMode // 文件权限
	UID  int         // 属主 uid（<0 跳过 chown）
	GID  int         // 属主 gid（<0 跳过 chown）
}

// saveKeyFile 原子写入密钥文件并修正权限与属主（keysFile.Save 的单文件版）
func saveKeyFile(p saveKeyFileParams) error {
	path, data, mode := p.Path, p.Data, p.Mode
	uid, gid := p.UID, p.GID
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, sshDirMode); err != nil {
		return fmt.Errorf(`%w: 创建 %s 失败: %v`, ErrPermission, dir, err)
	}
	_ = os.Chmod(dir, sshDirMode) // #nosec G302 -- SSH 目录按 OpenSSH 要求 0700（G302 不区分目录/文件）
	if uid >= 0 || gid >= 0 {
		_ = os.Chown(dir, uid, gid)
	}
	tmp := path + `.gopanel.tmp`
	// #nosec G304 -- 临时文件名派生自已校验的密钥路径（仅追加固定后缀）
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf(`%w: %v`, ErrPermission, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf(`写入 %s 失败: %w`, path, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`关闭 %s 失败: %w`, path, err)
	}
	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`设置 %s 权限失败: %w`, path, err)
	}
	if uid >= 0 || gid >= 0 {
		if err := os.Chown(tmp, uid, gid); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf(`设置 %s 属主失败: %w`, path, err)
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`替换 %s 失败: %w`, path, err)
	}
	return nil
}
