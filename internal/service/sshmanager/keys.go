package sshmanager

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"golang.org/x/crypto/ssh"
)

// authorized_keys 文件权限（OpenSSH 要求目录 700、文件 600）
const (
	sshDirMode  = os.FileMode(0o700)
	keyFileMode = os.FileMode(0o600)
)

// sshDirName SSH 用户目录名
const sshDirName = `.ssh`

// keysFile authorized_keys 管理器（按用户维度）
type keysFile struct {
	Path    string      // authorized_keys 绝对路径
	Lines   []string    // 原始行
	EOL     string      // 文件换行符（保留 CRLF 场景）
	TrailNL bool        // 文件是否以换行结尾
	Mode    os.FileMode // 文件权限（改写后保持不变）
	exists  bool        // 文件是否真实存在（不存在时为首次写入）
}

// loadKeysFile 读取用户的 authorized_keys（不存在时返回空集合，便于首次写入）
func loadKeysFile(home string) (*keysFile, error) {
	if strings.Compare(strings.TrimSpace(home), ``) == 0 {
		return nil, fmt.Errorf(`%w: 用户家目录为空`, ErrInvalidInput)
	}
	path := filepath.Join(home, sshDirName, `authorized_keys`)
	kf := &keysFile{Path: path, EOL: "\n", Mode: keyFileMode}
	// #nosec G304 -- 路径为按键名派生的 SSH 密钥文件（目录受控）
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		kf.exists = true
		text := string(data)
		if strings.Contains(text, "\r\n") {
			kf.EOL = "\r\n"
		}
		text = strings.ReplaceAll(text, "\r\n", "\n")
		kf.TrailNL = strings.HasSuffix(text, "\n")
		kf.Lines = strings.Split(text, "\n")
		if kf.TrailNL && len(kf.Lines) > 0 {
			kf.Lines = kf.Lines[:len(kf.Lines)-1]
		}
	case os.IsNotExist(err):
		kf.Lines = nil
	default:
		return nil, err
	}
	return kf, nil
}

// List 解析全部公钥记录
func (k *keysFile) List() []*sshdata.AuthorizedKey {
	out := make([]*sshdata.AuthorizedKey, 0, len(k.Lines))
	for i, line := range k.Lines {
		key := parseAuthorizedKeyLine(line, i+1)
		if key == nil {
			continue
		}
		out = append(out, key)
	}
	return out
}

// parseAuthorizedKeyLine 解析一行 authorized_keys（含被注释禁用的行）
func parseAuthorizedKeyLine(line string, lineNo int) *sshdata.AuthorizedKey {
	raw := line
	trimmed := strings.TrimSpace(line)
	disabled := false
	if strings.HasPrefix(trimmed, `#`) {
		disabled = true
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, `#`))
	}
	if strings.Compare(trimmed, ``) == 0 {
		return nil
	}
	pub, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(trimmed))
	if err != nil {
		return nil // 非公钥行（注释、空行、损坏行）直接跳过
	}
	keyType := pub.Type()
	if strings.Compare(keyType, ssh.KeyAlgoRSA) == 0 || strings.Compare(keyType, ssh.KeyAlgoRSASHA256) == 0 || strings.Compare(keyType, ssh.KeyAlgoRSASHA512) == 0 {
		// ssh-rsa 在部分环境下会被降级为 SHA-2 变体名，回读时统一展示为 ssh-rsa
		keyType = ssh.KeyAlgoRSA
	}
	body := base64.StdEncoding.EncodeToString(pub.Marshal())
	fp := ssh.FingerprintSHA256(pub)
	id := fmt.Sprintf(`%d:%s`, lineNo, shortHash(fp))
	return &sshdata.AuthorizedKey{
		ID:          id,
		Line:        lineNo,
		Type:        keyType,
		Key:         body,
		Fingerprint: fp,
		Comment:     comment,
		Options:     strings.Join(options, `,`),
		Disabled:    disabled,
		Raw:         raw,
	}
}

// shortHash 取字符串摘要前 8 位（仅用于生成稳定 ID）
func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf(`%x`, sum[:4])
}

// parsePublicKey 校验用户提交的公钥文本，返回规范化的单行公钥
func parsePublicKey(text string) (string, error) {
	text = strings.TrimSpace(text)
	if strings.Compare(text, ``) == 0 {
		return ``, fmt.Errorf(`%w: 公钥内容为空`, ErrInvalidInput)
	}
	// 兼容粘贴多行（如 ssh-keygen 输出带注释块）时取第一条有效公钥行
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			continue
		}
		normalized := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
		if strings.Compare(comment, ``) != 0 {
			normalized += ` ` + comment
		}
		return normalized, nil
	}
	return ``, fmt.Errorf(`%w: 未识别到合法的 SSH 公钥（支持 ssh-ed25519 / ssh-rsa / ecdsa-sha2-*）`, ErrInvalidInput)
}

// fingerprintOf 计算公钥指纹
func fingerprintOf(pubText string) string {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(pubText)))
	if err != nil {
		return ``
	}
	return ssh.FingerprintSHA256(pub)
}

// Add 追加公钥（重复公钥直接返回已存在错误）
