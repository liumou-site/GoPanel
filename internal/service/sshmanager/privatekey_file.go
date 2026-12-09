// privatekey_file.go 私钥文件的格式判定辅助：
// PEM 块类型识别、算法 / 指纹解析与命名约束。
package sshmanager

import (
	"encoding/pem"
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
)

// 私钥文件名保留字：这些是 ~/.ssh 下的功能性文件，禁止用作私钥名
var reservedKeyNames = map[string]struct{}{
	`authorized_keys`:  {},
	`authorized_keys2`: {},
	`known_hosts`:      {},
	`known_hosts.old`:  {},
	`config`:           {},
	`environment`:      {},
	`rc`:               {},
}

// privateKeyPEMTypes 可被 ssh 客户端识别的私钥 PEM 块类型
var privateKeyPEMTypes = map[string]struct{}{
	`RSA PRIVATE KEY`:       {},
	`PRIVATE KEY`:           {}, // PKCS#8
	`EC PRIVATE KEY`:        {}, // SEC1
	`DSA PRIVATE KEY`:       {},
	`ENCRYPTED PRIVATE KEY`: {},
	`OPENSSH PRIVATE KEY`:   {},
}

// validPrivateKeyName 校验私钥文件名：字母数字与 _ - .，不以 . 开头、
// 不以 .pub 结尾、避开保留字，长度 1~64。
func validPrivateKeyName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > 64 {
		return false
	}
	if strings.HasPrefix(name, `.`) || strings.HasSuffix(name, `.pub`) {
		return false
	}
	if _, reserved := reservedKeyNames[name]; reserved {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}

// privateKeyPEMType 返回数据中的私钥 PEM 块类型（非私钥内容时为空）
func privateKeyPEMType(data []byte) string {
	block, _ := pem.Decode(data)
	if block == nil {
		return ``
	}
	if _, ok := privateKeyPEMTypes[block.Type]; ok {
		return block.Type
	}
	return ``
}

// describePrivateKey 解析私钥数据，返回算法类型、指纹与是否加密。
// 加密私钥无法解密时回退用同名公钥文本推导指纹，仍不可得则为空。
func describePrivateKey(data []byte, pubText string) (keyType, fingerprint string, encrypted bool) {
	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		pub := signer.PublicKey()
		return pub.Type(), ssh.FingerprintSHA256(pub), false
	}
	var pe *ssh.PassphraseMissingError
	encrypted = errors.As(err, &pe) || strings.Compare(privateKeyPEMType(data), `ENCRYPTED PRIVATE KEY`) == 0
	if strings.Compare(pubText, ``) != 0 {
		if pub, _, _, _, perr := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(pubText))); perr == nil {
			return pub.Type(), ssh.FingerprintSHA256(pub), encrypted
		}
	}
	return privateKeyPEMType(data), ``, encrypted
}

// sshDirOf 返回目标用户 .ssh 目录（目标环境视角路径）
func (s *Service) sshDirOf(home string) string {
	return filepath.Join(s.resolve(home), sshDirName)
}
