package sshmanager

// key_service.go SSH 公钥管理的服务编排：目标用户解析 + authorized_keys 读写。
// 底层文件格式解析见 keys.go；从 service.go 抽离以控制单文件行数。

import (
	"bufio"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	sshdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/ssh"
)

// 默认管理 root 的密钥（1Panel 保持一致的默认行为）
const defaultKeyUser = `root`

// targetUser 解析目标用户信息（返回用户名、家目录、uid、gid）
func (s *Service) targetUser(name string) (string, string, int, int, error) {
	name = strings.TrimSpace(name)
	if name == `` {
		name = defaultKeyUser
	}
	if !validUserName(name) {
		return ``, ``, -1, -1, fmt.Errorf(`%w: 非法的用户名 %q`, ErrInvalidInput, name)
	}
	// 容器内管理宿主机用户时，优先读取宿主机 /etc/passwd
	home, uid, gid, ok := s.lookupHostUser(name)
	if !ok {
		u, err := user.Lookup(name)
		if err != nil {
			return ``, ``, -1, -1, fmt.Errorf(`%w: 系统用户 %s 不存在`, ErrInvalidInput, name)
		}
		uid, _ = strconv.Atoi(u.Uid)
		gid, _ = strconv.Atoi(u.Gid)
		home = u.HomeDir
	}
	if home == `` {
		home = `/root`
		if name != `root` {
			home = filepath.Join(`/home`, name)
		}
	}
	return name, home, uid, gid, nil
}

// validUserName 校验用户名（字母数字与 _ - . 组成，限制长度）
func validUserName(name string) bool {
	if name == `` || len(name) > 32 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return name != `.` && name != `..`
}

// lookupHostUser 从目标环境的 /etc/passwd 读取用户信息
func (s *Service) lookupHostUser(name string) (home string, uid, gid int, ok bool) {
	path := s.resolve(`/etc/passwd`)
	// #nosec G304 -- 路径为固定的 /etc/passwd（经服务内 resolve 解析）
	f, err := os.Open(path)
	if err != nil {
		return ``, -1, -1, false
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), `:`)
		if len(fields) < 6 || fields[0] != name {
			continue
		}
		u, err1 := strconv.Atoi(fields[2])
		g, err2 := strconv.Atoi(fields[3])
		if err1 != nil || err2 != nil {
			return fields[5], -1, -1, true
		}
		return fields[5], u, g, true
	}
	return ``, -1, -1, false
}

// ListKeys 列出目标用户 authorized_keys 中的公钥
func (s *Service) ListKeys(userName string) ([]*sshdata.AuthorizedKey, string, error) {
	name, home, _, _, err := s.targetUser(userName)
	if err != nil {
		return nil, ``, err
	}
	kf, err := loadKeysFile(s.resolve(home))
	if err != nil {
		return nil, ``, err
	}
	keys := kf.List()
	// 截断超长密钥体，避免列表接口返回过大内容（指纹足以辨识）
	for _, k := range keys {
		if len(k.Key) > 128 {
			k.Key = k.Key[:128] + `...`
		}
	}
	_ = name
	return keys, home, nil
}

// AddKey 新增公钥
func (s *Service) AddKey(userName, pubText string) (*sshdata.AuthorizedKey, error) {
	_, home, uid, gid, err := s.targetUser(userName)
	if err != nil {
		return nil, err
	}
	kf, err := loadKeysFile(s.resolve(home))
	if err != nil {
		return nil, err
	}
	key, err := kf.Add(pubText)
	if err != nil {
		return nil, err
	}
	if err := kf.Save(uid, gid); err != nil {
		return nil, err
	}
	return key, nil
}

// ToggleKey 启用/禁用公钥
func (s *Service) ToggleKey(userName, id string, disabled bool) error {
	_, home, uid, gid, err := s.targetUser(userName)
	if err != nil {
		return err
	}
	kf, err := loadKeysFile(s.resolve(home))
	if err != nil {
		return err
	}
	if err := kf.SetDisabled(strings.TrimSpace(id), disabled); err != nil {
		return err
	}
	return kf.Save(uid, gid)
}

// RemoveKey 删除公钥
func (s *Service) RemoveKey(userName, id string) error {
	_, home, uid, gid, err := s.targetUser(userName)
	if err != nil {
		return err
	}
	kf, err := loadKeysFile(s.resolve(home))
	if err != nil {
		return err
	}
	if err := kf.Remove(strings.TrimSpace(id)); err != nil {
		return err
	}
	return kf.Save(uid, gid)
}

// GenerateKey 生成密钥对（不落盘，由前端引导用户保存私钥）
//
// 私钥输出格式说明：ed25519 / ECDSA 输出 PKCS#8（BEGIN PRIVATE KEY），
// RSA 输出 PKCS#1（BEGIN RSA PRIVATE KEY）；三者均可被 OpenSSH 客户端直接使用。
func (s *Service) GenerateKey(kind sshdata.KeyType, bits int, comment string) (*sshdata.GeneratedKey, error) {
	return GenerateKeyPair(kind, bits, comment, ``)
}
