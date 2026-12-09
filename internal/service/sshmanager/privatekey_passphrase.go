// privatekey_passphrase.go SSH 私钥口令的托管：口令经面板统一密钥体系
// （internal/secret，AES-256-GCM）加密后，以侧车文件 <name>.gopanel-pass
// 与私钥同目录存放。侧车随私钥生命周期走：删除私钥时一并清理，
// 私钥名保留字校验（validPrivateKeyName）天然把侧车挡在合法私钥名之外。
package sshmanager

import (
	"os"
	"path/filepath"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// passFileSuffix 私钥口令侧车文件后缀（~/.ssh/<name>.gopanel-pass）
const passFileSuffix = `.gopanel-pass`

// passFilePath 返回私钥对应的口令侧车路径（dir 为 .ssh 目录绝对路径）
func passFilePath(dir, name string) string {
	return filepath.Join(dir, name+passFileSuffix)
}

// passphraseSaveParams 私钥口令托管参数。
type passphraseSaveParams struct {
	Home       string // 目标用户家目录
	Name       string // 私钥文件名
	Passphrase string // 口令（空 = 清理已托管侧车，保证「重新保存为无口令」语义完整）
	UID        int
	GID        int
}

// savePrivateKeyPassphrase 托管私钥口令：非空加密落盘（600、属主与目标用户一致），
// 空口令时清理已存在的侧车。
func (s *Service) savePrivateKeyPassphrase(p passphraseSaveParams) error {
	path := passFilePath(s.sshDirOf(p.Home), p.Name)
	if strings.Compare(p.Passphrase, ``) == 0 {
		_ = os.Remove(path)
		return nil
	}
	cipherText, err := secret.Encrypt(p.Passphrase, secret.ContextSSHKeyPassphrase)
	if err != nil {
		return err
	}
	return saveKeyFile(saveKeyFileParams{
		Path: path,
		Data: []byte(cipherText),
		Mode: keyFileMode,
		UID:  p.UID,
		GID:  p.GID,
	})
}

// readPrivateKeyPassphrase 读取托管的私钥口令（解密失败或未托管返回空与 false）。
// 返回值：(口令明文, 是否成功托管并解出)。
func (s *Service) readPrivateKeyPassphrase(home, name string) (string, bool) {
	// #nosec G304 -- 路径为按键名派生的口令侧车文件（目录受控）
	data, err := os.ReadFile(passFilePath(s.sshDirOf(home), name))
	if err != nil {
		return ``, false
	}
	plain, err := secret.Decrypt(string(data), secret.ContextSSHKeyPassphrase)
	if err != nil {
		return ``, false
	}
	return plain, true
}

// GetPrivateKeyPassphrase 返回私钥的托管口令（明文仅用于详情展示与复制）。
// 第二个返回值表示口令是否已在面板托管；未托管（无侧车或解密失败）时为 false。
func (s *Service) GetPrivateKeyPassphrase(userName, name string) (string, bool, error) {
	home, _, _, err := s.targetUser(userName)
	if err != nil {
		return ``, false, err
	}
	name = strings.TrimSpace(name)
	if !validPrivateKeyName(name) {
		return ``, false, nil
	}
	pass, ok := s.readPrivateKeyPassphrase(home, name)
	return pass, ok, nil
}

// removePrivateKeyPassphrase 清理私钥对应的口令侧车（按私钥绝对路径派生）。
func removePrivateKeyPassphrase(privPath string) {
	_ = os.Remove(privPath + passFileSuffix)
}
