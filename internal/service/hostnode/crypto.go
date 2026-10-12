// crypto.go 节点令牌加解密（委托 internal/secret 的统一密钥体系）。
//
// hostnode 是最后一个未加密落库的凭据域：令牌此前以明文存入 host_node.token，
// 且随列表接口下发（ISSUE #213 批次 2）。这里补齐两端：
//   - 落库：EncryptToken / DecryptToken（ContextHostNodeToken 独立子密钥）
//   - 出参：internal/model/hostnode.View 不再携带 Token，仅暴露 HasToken
package hostnode

import (
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
)

// EncryptToken 加密节点令牌明文；空字符串原样返回（表示「未设置」）。
func EncryptToken(plain string) (string, error) {
	return secret.Encrypt(plain, secret.ContextHostNodeToken)
}

// DecryptToken 解密节点令牌；空字符串原样返回（表示「未设置」）。
func DecryptToken(stored string) (string, error) {
	return secret.Decrypt(stored, secret.ContextHostNodeToken)
}
