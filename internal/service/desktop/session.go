// session.go 桌面会话标识与隧道内部帧识别。
//
// guacamole-common-js 的 WebSocketTunnel 在应用层自带一套「隧道内部消息」：
// 空 opcode（编码为 `0.`）+ 若干参数，用于下发会话 uuid 与客户端 500ms 保活
// ping。这些消息不属于 Guacamole 协议正文，绝不能转发给 guacd；本文件提供
// 轻量识别（只比较前缀，不解析整条指令，避免键鼠事件高频路径上做无谓开销）。
package desktop

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
)

// tunnelInternalPrefix 隧道内部帧前缀（空 opcode 后跟参数分隔符）。
var tunnelInternalPrefix = []byte(`0.,`)

// tunnelInternalBare 无参数的隧道内部帧。
var tunnelInternalBare = []byte(`0.;`)

// isTunnelInternalFrame 判断是否为隧道内部帧（空 opcode）。
//
// 每帧只承载一条指令（guacamole-common-js 的 sendMessage 一次一条），
// 因此只需判断首元素即可；guacd 侧不存在空 opcode 的合法指令。
func isTunnelInternalFrame(data []byte) bool {
	return bytes.HasPrefix(data, tunnelInternalPrefix) || bytes.Equal(data, tunnelInternalBare)
}

// sessionUUID 生成隧道会话标识（32 位 hex）。
// 仅用于前端记录 uuid 与日志关联，不参与鉴权（鉴权靠一次性票据）。
func sessionUUID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return `00000000000000000000000000000000`
	}
	return hex.EncodeToString(buf)
}
