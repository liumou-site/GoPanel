// parse.go 私钥解析：算法类型、SHA256 指纹与加密判定。
package localsshkey

import (
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"
)

// parsedKey 私钥解析结果
type parsedKey struct {
	keyType     string // 算法类型，如 ssh-ed25519
	fingerprint string // SHA256 指纹
	encrypted   bool   // 是否带口令
}

// parseKey 解析私钥文本；加密私钥无法离线解析时回退用同名公钥推导指纹。
func parseKey(data []byte, pubText string) (parsedKey, bool) {
	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		pub := signer.PublicKey()
		return parsedKey{keyType: pub.Type(), fingerprint: ssh.FingerprintSHA256(pub)}, true
	}
	var missing *ssh.PassphraseMissingError
	encrypted := errors.As(err, &missing) || strings.Compare(pemType(data), `ENCRYPTED PRIVATE KEY`) == 0
	if strings.Compare(pubText, ``) != 0 {
		if pub, _, _, _, perr := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(pubText))); perr == nil {
			return parsedKey{keyType: pub.Type(), fingerprint: ssh.FingerprintSHA256(pub), encrypted: encrypted}, true
		}
	}
	// 结构可识别但内容解析失败（多为加密私钥）：至少给出 PEM 块类型；
	// 解析不了就按「视同加密」处理，既不算出错误指纹，也提醒用户补口令
	if t := pemType(data); strings.Compare(t, ``) != 0 {
		return parsedKey{keyType: t, encrypted: true}, true
	}
	return parsedKey{}, false
}

// pubComment 从公钥文本（`type base64 comment…`）取备注字段。
func pubComment(pubText string) string {
	pubText = strings.TrimSpace(pubText)
	if strings.Compare(pubText, ``) == 0 {
		return ``
	}
	line, _, _ := strings.Cut(pubText, "\n")
	parts := strings.SplitN(line, ` `, 3)
	if len(parts) < 3 {
		return ``
	}
	return strings.TrimSpace(parts[2])
}
