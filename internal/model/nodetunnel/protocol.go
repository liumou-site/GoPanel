// Package nodetunnel 节点反向隧道协议。
//
// 背景：多主机节点的默认链路是「主节点主动拨号子节点」（反代 / 探测 / 采样
// 都要访问子节点的 address）。当子节点处于 NAT / 防火墙之后、主节点无法主动
// 连接时，链路必须反过来：由**子节点主动向主节点建立一条 WebSocket 长连接**
// （隧道），之后主节点往该节点的一切请求都复用这条隧道下发，响应原路返回。
//
// 鉴权模型（与 agent 协议互补，两端各守一层）：
//   - 建立隧道时：子节点携带 X-Node-API-Key（与节点 UUID 绑定的专属令牌），
//     主节点按 Key 反查节点记录并常数时间比对，同时**校验来源 IP**——隧道
//     端点默认要求来源 IP 属于该节点注册地址的主机（IP 白名单，可配置关闭
//     以适配 NAT 出口 IP 与注册地址不一致的部署）。
//   - 隧道建立后：连接内的一切请求都视为已通过鉴权（隧道身份在建立时锁定），
//     不再重复携带令牌；子节点把请求交由本机 /api/agent/* 链路执行时，仍由
//     NodeTokenAuth 用本机 Key 完成最后一公里校验，日志与审计不绕行。
//
// 数据面（一条隧道连接上复用三类语义）：
//   - REST：req/resp 一对请求-响应帧（探测、采样、资源接口、配置推送）；
//   - WebSocket 桥：ws_open 开启一条到子节点本地 agent WS 的桥（实时指标流
//     等），ws_data 双向搬运帧，ws_close 收敛关闭（浏览器与子节点本机之间
//     全双工透传，与现有「主节点直接反代 Upgrade」行为等价）；
//   - hello：子节点建立连接成功后首帧上报本机信息（协议版本 / 本机 API 端口，
//     端口供 WS 桥回环拨号使用）。
//
// 安全边界：隧道端点挂载在 agent 前缀下、刻意不经过 EntranceGuard 与登录会话
// （子节点不可能持有主节点的安全入口），身份完全由「令牌 + 来源 IP」双层校验
// 承担；端点只受理「主节点库中已存在的节点」，未注册令牌一律拒绝。
package nodetunnel

// ProtocolVersion 隧道协议版本。
const ProtocolVersion = `t1`

// TunnelPath 隧道端点路径（相对 /api/agent）。
const TunnelPath = `/tunnel`

// Kind 隧道帧类型。
type Kind string

// 帧类型枚举（保持精简，协议面只有这六种）。
const (
	// KindHello 子→主：隧道建立后的首帧（上报协议版本与本机 API 端口）。
	KindHello Kind = `hello`
	// KindRequest 主→子：REST 请求。
	KindRequest Kind = `req`
	// KindResp 子→主：REST 响应（含错误信封：code 非 200）。
	KindResp Kind = `resp`
	// KindWSOpen 主→子：开启一条 WebSocket 桥（携带目标 agent WS 路径）。
	KindWSOpen Kind = `ws_open`
	// KindWSData 双向：WebSocket 桥的数据 / 控制帧（op 为 gorilla 消息类型）。
	KindWSData Kind = `ws_data`
	// KindWSClose 双向：WebSocket 桥关闭（对端随后关闭本地 WS）。
	KindWSClose Kind = `ws_close`
)

// Hello 子节点在隧道建立后的首帧。
type Hello struct {
	// Protocol 隧道协议版本（主节点据此判断能力差异）。
	Protocol string `json:"protocol"`
	// Port 子节点本机 API 监听端口（WS 桥回环拨号用；0 表示不可回环）。
	Port int `json:"port"`
}

// Req 主→子 REST 请求。
// Path 为完整面板路径（形如 /api/agent/system/overview），子节点原样执行。
type Req struct {
	Id      string            `json:"id"`
	Method  string            `json:"m"`
	Path    string            `json:"p"`
	Query   string            `json:"q,omitempty"`
	Headers map[string]string `json:"h,omitempty"`
	Body    []byte            `json:"b,omitempty"` // 经 JSON base64 编码，二进制安全
}

// Resp 子→主 REST 响应。
type Resp struct {
	Id      string            `json:"id"`
	Code    int               `json:"c"`
	Headers map[string]string `json:"h,omitempty"`
	Body    []byte            `json:"b,omitempty"`
}

// WSOpen 主→子：WebSocket 桥开启参数（目标为子节点本机的 agent WS 路径）。
type WSOpen struct {
	Method  string            `json:"m"`
	Path    string            `json:"p"`
	Query   string            `json:"q,omitempty"`
	Headers map[string]string `json:"h,omitempty"`
}

// Message 隧道帧信封（全部字段按 Kind 使用）。
type Message struct {
	Kind  Kind    `json:"t"`
	Hello *Hello  `json:"hello,omitempty"`
	Req   *Req    `json:"req,omitempty"`
	Resp  *Resp   `json:"resp,omitempty"`
	Open  *WSOpen `json:"open,omitempty"`
	// Sid 桥会话 ID（ws_open 之后的所有 ws_data / ws_close 帧都携带）。
	Sid string `json:"sid,omitempty"`
	// Op 桥内帧的 gorilla websocket 消息类型（TextMessage/BinaryMessage/CloseMessage…）。
	Op int `json:"op,omitempty"`
	// Data 桥内的帧载荷（JSON base64 编码）。
	Data []byte `json:"d,omitempty"`
}
