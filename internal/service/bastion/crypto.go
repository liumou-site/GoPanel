// crypto.go 堡垒机凭据加解密（委托 internal/secret 的统一密钥体系）。
//
// 堡垒机凭据使用固定的密钥派生上下文 secret.ContextBastionCredential：
// 与 DNS 账号凭据共用同一把主密钥（env GOPANEL_BASTION_KEY → 密钥文件），
// 但派生子密钥彼此独立，一处用途的密文无法被另一处解开。
package bastion

import (
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
)

// EncryptCredential 加密凭据明文；空字符串原样返回（表示「未设置」）。
func EncryptCredential(plain string) (string, error) {
	return secret.Encrypt(plain, secret.ContextBastionCredential)
}

// DecryptCredential 解密凭据；空字符串原样返回（表示「未设置」）。
func DecryptCredential(stored string) (string, error) {
	return secret.Decrypt(stored, secret.ContextBastionCredential)
}
