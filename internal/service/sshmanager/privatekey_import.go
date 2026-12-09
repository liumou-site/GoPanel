// privatekey_import.go 导入已有私钥（手动粘贴 / 文件上传共用入口）：
// 校验可解析（未加密私钥可派生公钥与指纹；带口令私钥无法离线解析，
// 仅做 PEM 结构检查后原样保存，公钥由用户一并提供），落盘权限与生成一致。
package sshmanager

import (
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"golang.org/x/crypto/ssh"
)

// ImportPrivateKeyParams 导入私钥参数。
type ImportPrivateKeyParams struct {
	User       string // 目标用户（默认 root）
	Name       string // 私钥文件名（前端必填；空则自动命名 id_imported）
	PrivateKey string // 私钥 PEM 文本
	PublicKey  string // 可选公钥文本（未提供且私钥未加密时自动派生）
	Comment    string // 可选备注（写入派生公钥尾部）
	Passphrase string // 可选私钥口令（记录到面板托管，供详情查看 / 复制）
	InstallPub bool   // 同步把公钥写入 authorized_keys
}

// ImportPrivateKey 导入已有私钥并落盘到目标用户 ~/.ssh/<name>。
func (s *Service) ImportPrivateKey(p ImportPrivateKeyParams) (*sshdata.PrivateKey, *sshdata.GeneratedKey, error) {
	priv := strings.TrimSpace(p.PrivateKey)
	if strings.Compare(priv, ``) == 0 {
		return nil, nil, fmt.Errorf(`%w: 私钥内容不能为空`, ErrInvalidInput)
	}
	home, uid, gid, err := s.targetUser(p.User)
	if err != nil {
		return nil, nil, err
	}
	name, err := s.reservePrivateKeyName(home, p.Name, `id_imported`)
	if err != nil {
		return nil, nil, err
	}
	gen, err := buildImportedKey(priv, strings.TrimSpace(p.PublicKey), p.Comment)
	if err != nil {
		return nil, nil, err
	}
	if err := s.persistKeyPair(sshdata.PersistKeyPairParams{Home: home, Name: name, Priv: gen.PrivateKey, Pub: gen.PublicKey, UID: uid, GID: gid}); err != nil {
		return nil, nil, err
	}
	if err := s.savePrivateKeyPassphrase(passphraseSaveParams{Home: home, Name: name, Passphrase: p.Passphrase, UID: uid, GID: gid}); err != nil {
		return nil, nil, fmt.Errorf(`托管私钥口令失败: %w`, err)
	}
	if p.InstallPub && strings.Compare(gen.PublicKey, ``) != 0 {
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

// buildImportedKey 校验导入私钥并汇总 GeneratedKey：
// 未加密私钥解析成功后可派生公钥（未提供时）；带口令私钥无法离线解析，
// 仅保留 PEM 结构检查，公钥只能由用户一并提供。
func buildImportedKey(priv, pub, comment string) (*sshdata.GeneratedKey, error) {
	block, _ := pem.Decode([]byte(priv))
	if block == nil || !strings.Contains(block.Type, `PRIVATE KEY`) {
		return nil, fmt.Errorf(`%w: 无法识别的私钥内容（需要 PEM 格式私钥）`, ErrInvalidInput)
	}
	key, err := ssh.ParseRawPrivateKey([]byte(priv))
	if err != nil {
		var missing *ssh.PassphraseMissingError
		if errors.As(err, &missing) {
			return &sshdata.GeneratedKey{
				PrivateKey: priv,
				PublicKey:  pub,
				Comment:    comment,
			}, nil
		}
		return nil, fmt.Errorf(`%w: 私钥解析失败: %v`, ErrInvalidInput, err)
	}
	sshPub, err := ssh.NewPublicKey(publicOf(key))
	if err != nil {
		return nil, fmt.Errorf(`%w: 导出公钥失败: %v`, ErrInvalidInput, err)
	}
	if strings.Compare(pub, ``) == 0 {
		pub = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
		if strings.Compare(comment, ``) != 0 {
			pub += ` ` + comment
		}
	}
	return &sshdata.GeneratedKey{
		PrivateKey:  priv,
		PublicKey:   pub,
		Fingerprint: ssh.FingerprintSHA256(sshPub),
		Comment:     comment,
	}, nil
}

// persistKeyPair 私钥 + 公钥原子落盘（私钥 600，公钥 644，属主与目标用户一致）。
func (s *Service) persistKeyPair(p sshdata.PersistKeyPairParams) error {
	dir := s.sshDirOf(p.Home)
	if err := saveKeyFile(saveKeyFileParams{Path: filepath.Join(dir, p.Name), Data: []byte(p.Priv), Mode: keyFileMode, UID: p.UID, GID: p.GID}); err != nil {
		return err
	}
	if strings.Compare(p.Pub, ``) == 0 {
		return nil
	}
	return saveKeyFile(saveKeyFileParams{Path: filepath.Join(dir, p.Name+`.pub`), Data: []byte(p.Pub + "\n"), Mode: os.FileMode(0o644), UID: p.UID, GID: p.GID})
}

// appendAuthorizedKey 把公钥追加进目标用户 authorized_keys。
func (s *Service) appendAuthorizedKey(home string, uid, gid int, pub string) error {
	kf, err := loadKeysFile(s.resolve(home))
	if err != nil {
		return err
	}
	if _, err := kf.Add(pub); err != nil {
		return err
	}
	return kf.Save(uid, gid)
}
