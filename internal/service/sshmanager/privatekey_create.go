// privatekey_create.go SSH 私钥的新建：生成密钥对并落盘（可选同步 authorized_keys）。
// 与 privatekey.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 列出 / 查看 / 删除见 privatekey.go，原子落盘工具见 privatekey_save.go。
package sshmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sshdata "cnb.cool/liumou.site/GoPanel/internal/model/ssh"
)

// CreatePrivateKey 生成密钥对并把私钥落盘到目标用户 ~/.ssh/<name>。
// Name 留空时自动命名（id_<type>、id_<type>_2 …）；显式命名冲突时报错。
func (s *Service) CreatePrivateKey(p CreatePrivateKeyParams) (*sshdata.PrivateKey, *sshdata.GeneratedKey, error) {
	userName, name, kind, bits := p.User, p.Name, p.Kind, p.Bits
	comment, installPub := p.Comment, p.InstallPub
	_, home, uid, gid, err := s.targetUser(userName)
	if err != nil {
		return nil, nil, err
	}
	if !kind.Valid() {
		return nil, nil, fmt.Errorf(`%w: 不支持的密钥类型 %s`, ErrInvalidInput, kind)
	}
	name = strings.TrimSpace(name)
	if name != `` && !validPrivateKeyName(name) {
		return nil, nil, fmt.Errorf(`%w: 非法的私钥名称 %q（仅允许字母数字与 _ - .，且避开功能性文件名）`, ErrInvalidInput, name)
	}
	dir := s.sshDirOf(home)
	if name == `` {
		name = s.freePrivateKeyName(dir, `id_`+string(kind))
	} else if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		return nil, nil, fmt.Errorf(`%w: 私钥 %s 已存在`, ErrInvalidInput, name)
	}
	gen, err := GenerateKeyPair(kind, bits, comment)
	if err != nil {
		return nil, nil, err
	}
	if err := saveKeyFile(saveKeyFileParams{Path: filepath.Join(dir, name), Data: []byte(gen.PrivateKey), Mode: keyFileMode, UID: uid, GID: gid}); err != nil {
		return nil, nil, err
	}
	if err := saveKeyFile(saveKeyFileParams{Path: filepath.Join(dir, name+`.pub`), Data: []byte(gen.PublicKey + "\n"), Mode: os.FileMode(0o644), UID: uid, GID: gid}); err != nil {
		return nil, nil, err
	}
	if installPub {
		kf, kerr := loadKeysFile(s.resolve(home))
		if kerr != nil {
			return nil, nil, kerr
		}
		if _, kerr := kf.Add(gen.PublicKey); kerr != nil {
			return nil, nil, kerr
		}
		if kerr := kf.Save(uid, gid); kerr != nil {
			return nil, nil, kerr
		}
	}
	item, err := s.statPrivateKey(home, name)
	if err != nil {
		return nil, nil, err
	}
	return item, gen, nil
}
