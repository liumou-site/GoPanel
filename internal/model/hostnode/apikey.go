// apikey.go 节点专属 API Key 的形态定义（两端共用的协议常量）。
//
// 放在模型层的原因：主节点（生成/校验）与子节点（校验本机收到的 Key）
// 都要解析同一枚 Key 的节点 UUID，协议只应有一处定义。
package hostnode

import "strings"

// APIKeyPrefix 节点专属 API Key 前缀（与系统级 API Key 的 gpk_ 区隔）。
const APIKeyPrefix = `gnk_`

// apiKeySegments 去掉前缀后按 `_` 切分的段数（节点 UUID + 随机串）。
const apiKeySegments = 2

// ParseAPIKeyNode 取出 API Key 内嵌的节点 UUID；格式非法返回空串。
//
// 这是「Key 与节点 ID 绑定、不可复用」的校验入口：子节点收到请求时，
// 必须用本函数解出 UUID 并与本机节点 ID 比对。
func ParseAPIKeyNode(apiKey string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(apiKey), APIKeyPrefix)
	if !ok {
		return ``
	}
	parts := strings.Split(rest, `_`)
	if len(parts) != apiKeySegments || strings.Compare(parts[0], ``) == 0 || strings.Compare(parts[1], ``) == 0 {
		return ``
	}
	return parts[0]
}
