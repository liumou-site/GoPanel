// model.go nodeagent 域的协议常量与领域说明。
//
// 领域说明：nodeagent 是「本机作为子节点」这一侧的模型集合。
// 多主机节点由两端组成，两端的职责与凭据完全不同：
//
//	主节点（hostnode 域）  管理受管节点：CRUD / 探测 / 令牌签发与保管 / 请求反代
//	子节点（nodeagent 域） 本机接受管理：接入令牌保管 / 协议应答 / 资源接口对主节点开放
//
// 命名空间与凭据约定：
//   - 主节点请求一律带 X-Node-Token 头（明文令牌，TLS 外由反代链路承载）；
//   - 子节点把同一枚令牌经 internal/secret（ContextNodeAgentToken）加密后存入 KV 表，
//     校验时解密比对；库中无明文，两端 context 不得互换。
package nodeagent

// ProtocolVersion agent 协议版本。主节点据此判断子节点能力（当前仅 v1）。
const ProtocolVersion = `v1`

// APIPrefix agent 协议端点前缀（子节点侧路由 / 主节点反向代理的拼接基准）。
//
// 该前缀刻意不走 EntranceGuard：主节点不可能持有子节点的安全入口路径，
// 鉴权完全由 X-Node-Token 承担（见 middleware.NodeTokenAuth）。
const APIPrefix = `/api/agent`

// HeaderToken 主节点反代请求携带的节点令牌头名。
const HeaderToken = `X-Node-Token` // #nosec G101 -- 这是 HTTP 头名常量，不是凭据

// 本机接入信息在 KV 表中的存放位置（type / key）。
const (
	KVType = `nodeagent` // KV type：nodeagent 域
	KVKey  = `token`     // KV key：接入令牌（值经 internal/secret 加密）
	// KVKeyMaster 已接入的主节点访问地址（明文）。
	//
	// 地址不是凭据：它只是「我的主节点在哪」，泄漏不构成接管；
	// 令牌才是凭据，所以两者分开存，地址明文便于排障时直接查库确认。
	KVKeyMaster = `master`
)

// 配置推送支持的配置类型（主节点 AgentConfigPush.Type 的取值域）。
const (
	ConfigTypeCaddyfile = `caddyfile` // Caddy 站点片段
	ConfigTypeNginx     = `nginx`     // Nginx 站点片段
)

// 配置推送落盘根目录（相对面板工作目录）。
const ConfigDir = `data/node-config`

// MaxConfigSize 单次配置推送的正文上限（字节）；超出直接拒绝，避免撑爆节点磁盘。
const MaxConfigSize = 1 << 20 // 1 MiB

// VerifyReason 节点令牌校验的结论。
//
// 放在模型层的原因：鉴权中间件（middleware.NodeTokenAuth）要按结论区分失败原因，
// 而 middleware 不应依赖 service 包；这里承载的是「校验结论」这一协议语义。
//
// 三种失败必须分开：没带令牌属调用方实现问题，未接入是本机还没做接入动作，
// 不匹配则是双方令牌不同步（多半是主节点重置过）。混成一句「令牌无效」，
// 排障时只能靠猜。
type VerifyReason int

const (
	// VerifyOK 令牌正确
	VerifyOK VerifyReason = iota
	// VerifyNoToken 请求未携带令牌
	VerifyNoToken
	// VerifyNotJoined 本机未接入任何主节点（或本机凭证读取失败）
	VerifyNotJoined
	// VerifyMismatch 令牌与本机保存的不一致
	VerifyMismatch
)

// String 返回结论的中文描述（直接用作日志字段值）。
func (r VerifyReason) String() string {
	switch r {
	case VerifyOK:
		return `通过`
	case VerifyNoToken:
		return `请求未携带节点令牌`
	case VerifyNotJoined:
		return `本机尚未接入主节点`
	default:
		return `令牌与本机保存的不一致`
	}
}
