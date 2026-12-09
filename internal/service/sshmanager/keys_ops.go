// keys_ops.go authorized_keys 文件写操作：新增 / 禁用 / 删除 / 渲染 / 保存。
package sshmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// Add 追加公钥（重复公钥会被拒绝）
func (k *keysFile) Add(pubText string) (*sshdata.AuthorizedKey, error) {
	normalized, err := parsePublicKey(pubText)
	if err != nil {
		return nil, err
	}
	fp := fingerprintOf(normalized)
	for _, exist := range k.List() {
		if strings.Compare(fp, ``) != 0 && strings.Compare(exist.Fingerprint, fp) == 0 {
			return nil, fmt.Errorf(`%w: 该公钥已存在（%s）`, ErrInvalidInput, fp)
		}
	}
	k.ensureTrailingNewline()
	k.Lines = append(k.Lines, normalized)
	return parseAuthorizedKeyLine(normalized, len(k.Lines)), nil
}

// SetDisabled 启用/禁用指定公钥（禁用即注释掉该行，不改变内容）
func (k *keysFile) SetDisabled(id string, disabled bool) error {
	for i, line := range k.Lines {
		key := parseAuthorizedKeyLine(line, i+1)
		if key == nil || strings.Compare(key.ID, id) != 0 {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if disabled {
			if !strings.HasPrefix(trimmed, `#`) {
				k.Lines[i] = `#` + trimmed
			}
		} else {
			k.Lines[i] = strings.TrimSpace(strings.TrimPrefix(trimmed, `#`))
		}
		return nil
	}
	return fmt.Errorf(`%w: 未找到公钥 %s`, ErrNotFound, id)
}

// Remove 删除指定公钥
func (k *keysFile) Remove(id string) error {
	for i, line := range k.Lines {
		key := parseAuthorizedKeyLine(line, i+1)
		if key == nil || strings.Compare(key.ID, id) != 0 {
			continue
		}
		k.Lines = append(k.Lines[:i], k.Lines[i+1:]...)
		return nil
	}
	return fmt.Errorf(`%w: 未找到公钥 %s`, ErrNotFound, id)
}

// ensureTrailingNewline 保证已有内容以换行结尾（追加时不粘连上一行）
func (k *keysFile) ensureTrailingNewline() {
	if len(k.Lines) == 0 {
		return
	}
	k.TrailNL = true
}

// render 渲染文件内容
func (k *keysFile) render() string {
	body := strings.Join(k.Lines, k.EOL)
	if k.TrailNL && strings.Compare(body, ``) != 0 {
		body += k.EOL
	}
	return body
}

// Save 原子写回 authorized_keys，并按 OpenSSH 要求修正权限 // #nosec G302 -- SSH 目录按 OpenSSH 要求 0700（G302 不区分目录/文件）
// （目录 700、文件 600），否则 sshd 会拒绝使用该文件。
func (k *keysFile) Save(uid, gid int) error {
	dir := filepath.Dir(k.Path)
	if err := os.MkdirAll(dir, sshDirMode); err != nil {
		return fmt.Errorf(`%w: 创建 %s 失败: %v`, ErrPermission, dir, err)
	}
	_ = os.Chmod(dir, sshDirMode) // #nosec G302 -- SSH 目录按 OpenSSH 要求 0700（G302 不区分目录/文件）
	if uid >= 0 || gid >= 0 {
		_ = os.Chown(dir, uid, gid)
	}
	tmp := k.Path + `.gopanel.tmp`
	// #nosec G304 -- 临时文件名派生自已校验的密钥路径（仅追加固定后缀）
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, keyFileMode)
	if err != nil {
		return fmt.Errorf(`%w: %v`, ErrPermission, err)
	}
	if _, err := f.WriteString(k.render()); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf(`写入 %s 失败: %w`, k.Path, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`关闭 %s 失败: %w`, k.Path, err)
	}
	if err := os.Chmod(tmp, keyFileMode); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`设置 %s 权限失败: %w`, k.Path, err)
	}
	if uid >= 0 || gid >= 0 {
		if err := os.Chown(tmp, uid, gid); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf(`设置 %s 属主失败: %w`, k.Path, err)
		}
	}
	if err := os.Rename(tmp, k.Path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf(`替换 %s 失败: %w`, k.Path, err)
	}
	k.exists = true
	return nil
}
