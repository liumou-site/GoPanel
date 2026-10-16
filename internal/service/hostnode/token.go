// token.go 节点接入令牌的签发。
//
// 令牌由主节点生成（不是用户手填）：语义上「主节点下发、子节点接收」，
// 生成后仅在创建/重置的响应里明文返回一次，库中只留经 internal/secret
// 加密的密文（ContextHostNodeToken）。
package hostnode

import (
	"crypto/rand"
	"encoding/hex"
)

// tokenBytes 令牌随机字节数；32 字节 → 64 位十六进制字符，
// 与 host_node.token 列宽（size:128）留有余量，穷举不可行。
const tokenBytes = 32

// newToken 生成节点接入令牌（crypto/rand）。
// 随机源不可用时返回空串，由调用方按错误处理——绝不用时间戳等可预测值兜底。
func newToken() string {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``
	}
	return hex.EncodeToString(buf)
}
