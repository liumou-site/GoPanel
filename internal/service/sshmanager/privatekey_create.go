// privatekey_create.go SSH 私钥的新建：生成密钥对并落盘（可选同步 authorized_keys）。
// 与 privatekey.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 列出 / 查看 / 删除见 privatekey.go，落盘 / 导入见 privatekey_save.go / privatekey_import.go。
package sshmanager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// CreatePrivateKey 生成密钥对并把私钥落盘到目标用户 ~/.ssh/<name>。
// Name 留空时自动命名（id_<type>、id_<type>_2 …）；显式命名冲突时报错。
func (s *Service) CreatePrivateKey(p CreatePrivateKeyParams) (*sshdata.PrivateKey, *sshdata.GeneratedKey, error) {
	userName, name, kind, bits := p.User, p.Name, p.Kind, p.Bits
	comment, installPub, passphrase := p.Comment, p.InstallPub, p.Passphrase
	home, uid, gid, err := s.targetUser(userName)
	if err != nil {
		return nil, nil, err
	}
	if !kind.Valid() {
		return nil, nil, fmt.Errorf(`%w: 不支持的密钥类型 %s`, ErrInvalidInput, kind)
	}
	name, err = s.reservePrivateKeyName(home, name, `id_`+string(kind))
	if err != nil {
		return nil, nil, err
	}
	gen, err := GenerateKeyPair(kind, bits, comment, passphrase)
	if err != nil {
		return nil, nil, err
	}
	if err := s.persistKeyPair(sshdata.PersistKeyPairParams{Home: home, Name: name, Priv: gen.PrivateKey, Pub: gen.PublicKey, UID: uid, GID: gid}); err != nil {
		return nil, nil, err
	}
	if err := s.savePrivateKeyPassphrase(passphraseSaveParams{Home: home, Name: name, Passphrase: passphrase, UID: uid, GID: gid}); err != nil {
		return nil, nil, fmt.Errorf(`托管私钥口令失败: %w`, err)
	}
	if installPub {
		if err := s.appendAuthorizedKey(home, uid, gid, gen.PublicKey); err != nil {
			return nil, nil, err
		}
	}
	item, err := s.statPrivateKey(home, name)
	if err != nil {
		return nil, nil, err
	}
	return item, gen, nil
}

// reservePrivateKeyName 校验 / 生成私钥文件名并确认不冲突（显式命名冲突时报错）。
func (s *Service) reservePrivateKeyName(home, name, autoBase string) (string, error) {
	name = strings.TrimSpace(name)
	if strings.Compare(name, ``) != 0 && !validPrivateKeyName(name) {
		return ``, fmt.Errorf(`%w: 非法的私钥名称 %q（仅允许字母数字与 _ - .，且避开功能性文件名）`, ErrInvalidInput, name)
	}
	dir := s.sshDirOf(home)
	if strings.Compare(name, ``) == 0 {
		return s.freePrivateKeyName(dir, autoBase), nil
	}
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		return ``, fmt.Errorf(`%w: 私钥 %s 已存在`, ErrInvalidInput, name)
	}
	return name, nil
}
