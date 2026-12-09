// apikey.go 节点专属 API Key 的生成、解析与保管（主节点侧）。
//
// Key 形态：gnk_<节点UUID>_<64 位十六进制随机>
//
//   - 前缀 gnk_ 与系统级 API Key（gpk_）区隔，避免维护者把两者混为一谈；
//   - 内嵌节点 UUID 是「与节点 ID 绑定、不可复用」的落点：子节点校验时会
//     解出该 UUID 并与本机保存的节点 ID 比对，Key 拿到别的节点上必然失败；
//   - 明文只在审批通过后由申请方领取一次，库中只留密文
//     （ContextHostNodeAPIKey），不提供手动重置入口，删除节点即失效。
package hostnode

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// TunnelIdentity 节点隧道连接校验通过后的身份（供 nodetunnel 受理端点使用）。
type TunnelIdentity struct {
	// Uuid 节点 UUID（隧道注册表按它索引）。
	Uuid string
	// Address 节点注册地址（形如 http://10.0.0.2:12395），是 IP 白名单的比对依据。
	Address string
}

// TunnelIdentify 校验一条隧道连接的节点 API Key，通过则返回节点身份。
//
// 语义与子节点侧 VerifyReason 相反方向：这里主节点是「管理方」，手里存着各
// 节点的 Key 密文，按 Key 内嵌 UUID 反查记录、解密出明文再常数时间比对。
// 任何失败统一返回 ErrUnauthorized（不区分「节点不存在 / 密钥错」），避免
// 攻击者用隧道端点枚举节点 UUID。
func (s *Service) TunnelIdentify(apiKey string) (*TunnelIdentity, error) {
	apiKey = strings.TrimSpace(apiKey)
	if strings.Compare(apiKey, ``) == 0 {
		return nil, berrors.ErrUnauthorized
	}
	uuid := hostnodedata.ParseAPIKeyNode(apiKey)
	if strings.Compare(uuid, ``) == 0 {
		return nil, berrors.ErrUnauthorized
	}
	node, err := s.loadEntity(uuid)
	if err != nil {
		return nil, berrors.ErrUnauthorized
	}
	want, err := DecryptAPIKey(node.ApiKey)
	if err != nil || strings.Compare(want, ``) == 0 {
		return nil, berrors.ErrUnauthorized
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(apiKey)) != 1 {
		return nil, berrors.ErrUnauthorized
	}
	return &TunnelIdentity{Uuid: node.Uuid, Address: node.Address}, nil
}

const (
	// apiKeyBytes 随机部分字节数（32 字节 → 64 位十六进制，穷举不可行）
	apiKeyBytes = 32
)

// newAPIKey 生成与节点 UUID 绑定的专属 API Key。
// 随机源不可用时返回空串，由调用方按错误处理——绝不用时间戳等可预测值兜底。
func newAPIKey(nodeUuid string) string {
	nodeUuid = strings.TrimSpace(nodeUuid)
	if strings.Compare(nodeUuid, ``) == 0 {
		return ``
	}
	buf := make([]byte, apiKeyBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``
	}
	return hostnodedata.APIKeyPrefix + nodeUuid + `_` + hex.EncodeToString(buf)
}

// HashApplySecret 申请凭据摘要：主节点只存摘要，申请方持明文。
func HashApplySecret(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(sum[:])
}

// EncryptAPIKey 加密 API Key 明文（落库前调用）。
func EncryptAPIKey(plain string) (string, error) {
	return secret.Encrypt(plain, secret.ContextHostNodeAPIKey)
}

// DecryptAPIKey 解密库中的 API Key 密文。
func DecryptAPIKey(stored string) (string, error) {
	return secret.Decrypt(stored, secret.ContextHostNodeAPIKey)
}
