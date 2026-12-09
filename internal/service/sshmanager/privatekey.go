// privatekey.go SSH 私钥管理：列出 / 创建（生成并落盘）/ 查看 / 删除
// 目标用户 ~/.ssh 下的私钥文件。落盘格式与 keygen.go 的生成逻辑一致，
// 文件权限与属主处理对齐 keys_ops.go（目录 700、私钥 600、公钥 644）。
package sshmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// ListPrivateKeys 列出目标用户 ~/.ssh 下的私钥文件（按名称排序）
func (s *Service) ListPrivateKeys(userName string) ([]*sshdata.PrivateKey, string, error) {
	home, _, _, err := s.targetUser(userName)
	if err != nil {
		return nil, ``, err
	}
	dir := s.sshDirOf(home)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*sshdata.PrivateKey{}, home, nil
		}
		return nil, ``, fmt.Errorf(`读取 %s 失败: %w`, dir, err)
	}
	list := make([]*sshdata.PrivateKey, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if !validPrivateKeyName(name) {
			continue
		}
		if strings.HasSuffix(name, passFileSuffix) {
			continue // 口令侧车文件不作为私钥档案展示
		}
		item, err := s.statPrivateKey(home, name)
		if err != nil {
			continue // 无权限或读取失败的条目跳过，不阻断整个列表
		}
		if item == nil {
			continue
		}
		list = append(list, item)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, home, nil
}

// statPrivateKey 读取单个私钥文件的档案信息（非私钥内容返回 nil）
func (s *Service) statPrivateKey(home, name string) (*sshdata.PrivateKey, error) {
	abs := filepath.Join(s.sshDirOf(home), name)
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- 路径为按键名派生的 SSH 私钥文件（目录受控）
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	if strings.Compare(privateKeyPEMType(data), ``) == 0 {
		return nil, nil
	}
	pubText := s.readPubText(home, name)
	keyType, fingerprint, encrypted := describePrivateKey(data, pubText)
	return &sshdata.PrivateKey{
		Name:        name,
		Type:        keyType,
		Fingerprint: fingerprint,
		Comment:     pubKeyComment(pubText),
		Encrypted:   encrypted,
		HasPub:      strings.Compare(pubText, ``) != 0,
		Size:        info.Size(),
		Updated:     info.ModTime().Unix(),
		Path:        filepath.Join(home, sshDirName, name),
	}, nil
}

// pubKeyComment 从公钥文本（`type base64 comment…` 格式）取备注字段；
// 无备注或格式不符返回空。
func pubKeyComment(pubText string) string {
	pubText = strings.TrimSpace(pubText)
	if strings.Compare(pubText, ``) == 0 {
		return ``
	}
	// 备注是第三个字段起的所有内容（可含空格），按行首条解析
	line, _, _ := strings.Cut(pubText, "\n")
	parts := strings.SplitN(line, ` `, 3)
	if len(parts) < 3 {
		return ``
	}
	return strings.TrimSpace(parts[2])
}

// readPubText 读取同名 .pub 公钥内容（不存在或读取失败返回空）
func (s *Service) readPubText(home, name string) string {
	// #nosec G304 -- 路径为按键名派生的 SSH 公钥文件（目录受控）
	data, err := os.ReadFile(filepath.Join(s.sshDirOf(home), name+`.pub`))
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(data))
}

// CreatePrivateKeyParams 创建私钥参数。
type CreatePrivateKeyParams struct {
	User       string          // 目标用户（默认 root）
	Name       string          // 私钥文件名（空 = 自动命名）
	Kind       sshdata.KeyType // 密钥算法类型
	Bits       int             // 密钥位数（0 = 按算法默认值）
	Comment    string          // 公钥注释
	Passphrase string          // 私钥口令（空 = 不加密；非空按 OpenSSH 加密格式落盘）
	InstallPub bool            // 同步把公钥写入 authorized_keys
}

// freePrivateKeyName 在 dir 中寻找未占用的名称：base、base_2、base_3 …
func (s *Service) freePrivateKeyName(dir, base string) string {
	candidate := base
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf(`%s_%d`, base, i)
	}
}

// GetPrivateKey 返回私钥详情（含 PEM 私钥内容与同名公钥内容）
func (s *Service) GetPrivateKey(userName, name string) (*sshdata.PrivateKey, string, string, error) {
	home, _, _, err := s.targetUser(userName)
	if err != nil {
		return nil, ``, ``, err
	}
	name = strings.TrimSpace(name)
	if !validPrivateKeyName(name) {
		return nil, ``, ``, fmt.Errorf(`%w: 非法的私钥名称 %q`, ErrInvalidInput, name)
	}
	item, err := s.statPrivateKey(home, name)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ``, ``, fmt.Errorf(`%w: 私钥 %s 不存在`, ErrNotFound, name)
		}
		return nil, ``, ``, err
	}
	if item == nil {
		return nil, ``, ``, fmt.Errorf(`%w: %s 不是私钥文件`, ErrInvalidInput, name)
	}
	// #nosec G304 -- 路径为按键名派生的 SSH 私钥文件（目录受控）
	privData, err := os.ReadFile(filepath.Join(s.sshDirOf(home), name))
	if err != nil {
		return nil, ``, ``, err
	}
	return item, string(privData), s.readPubText(home, name), nil
}

// DeletePrivateKey 删除私钥（同名 .pub 一并删除）。
// 删除前校验目标确为私钥文件，防止误删 authorized_keys 等功能性文件。
func (s *Service) DeletePrivateKey(userName, name string) error {
	home, _, _, err := s.targetUser(userName)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if !validPrivateKeyName(name) {
		return fmt.Errorf(`%w: 非法的私钥名称 %q`, ErrInvalidInput, name)
	}
	abs := filepath.Join(s.sshDirOf(home), name)
	// #nosec G304 -- 路径为按键名派生的 SSH 私钥文件（目录受控）
	data, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf(`%w: 私钥 %s 不存在`, ErrNotFound, name)
		}
		return err
	}
	if strings.Compare(privateKeyPEMType(data), ``) == 0 {
		return fmt.Errorf(`%w: %s 不是私钥文件，拒绝删除`, ErrInvalidInput, name)
	}
	if err := os.Remove(abs); err != nil {
		return fmt.Errorf(`删除 %s 失败: %w`, abs, err)
	}
	_ = os.Remove(abs + `.pub`)     // 公钥不存在时忽略
	removePrivateKeyPassphrase(abs) // 口令侧车一并清理（不存在时忽略）
	return nil
}
