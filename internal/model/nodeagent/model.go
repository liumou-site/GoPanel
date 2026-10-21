// model.go nodeagent 域的协议常量与领域说明。
//
// 领域说明：nodeagent 是「本机作为子节点」这一侧的模型集合。
// 多主机节点由两端组成，两端的职责与凭据：
//
//	主节点（hostnode 域）  审批接入申请、保管节点专属 API Key、反代资源请求
//	子节点（nodeagent 域） 申请接入 / 领取 API Key / 协议应答 / 资源接口对主节点开放
//
// 凭据模型（API Key，与节点 ID 强绑定）：
//   - 主节点审批通过时生成 `gnk_<节点UUID>_<随机>`，明文只回传给申请方一次；
//   - 主节点请求一律带 X-Node-API-Key 头；子节点校验时先从 Key 里解出节点
//     UUID，必须与本机保存的节点 ID 完全一致，再用常数时间比对密钥本体；
//   - 同一枚 Key 换到别的节点上会因 UUID 不匹配直接失败，不可复用；
//   - 子节点把 Key 经 internal/secret（ContextNodeAgentAPIKey）加密后存入 KV，
//     库中无明文，两端 context 不得互换。
package nodeagent

// ProtocolVersion agent 协议版本。主节点据此判断子节点能力（当前仅 v1）。
const ProtocolVersion = `v1`

// APIPrefix agent 协议端点前缀（子节点侧路由 / 主节点反向代理的拼接基准）。
//
// 该前缀刻意不走 EntranceGuard：主节点不可能持有子节点的安全入口路径，
// 鉴权完全由 X-Node-API-Key 承担（见 middleware.NodeTokenAuth）。
const APIPrefix = `/api/agent`

// HeaderAPIKey 主节点请求携带的节点专属 API Key 头名。
const HeaderAPIKey = `X-Node-API-Key` // #nosec G101 -- 这是 HTTP 头名常量，不是凭据

// HeaderApplySecret 申请方轮询审批结果时携带的申请凭据头名。
//
// 与 API Key 分离：申请还没被批准时节点没有任何身份，只能用申请时
// 本机生成的这枚 secret 证明「这张申请是我提的」，避免他人抢先领取 Key。
const HeaderApplySecret = `X-Apply-Secret` // #nosec G101 -- 这是 HTTP 头名常量，不是凭据

// 本机接入信息在 KV 表中的存放位置（type / key）。
const (
	KVType = `nodeagent` // KV type：nodeagent 域
	// KVKeyAPIKey 领取到的节点专属 API Key（值经 internal/secret 加密）。
	KVKeyAPIKey = `apikey`
	// KVKeyNodeUuid 主节点分配的节点 UUID（明文）：API Key 必须与它绑定。
	KVKeyNodeUuid = `node_uuid`
	// KVKeyRequestId 本机生成的申请幂等键（明文，重复提交时不新建申请）。
	KVKeyRequestId = `request_id`
	// KVKeyApplyUuid 最近一次接入申请的申请 ID（明文，用于轮询审批结果）。
	KVKeyApplyUuid = `apply_uuid`
	// KVKeyApplySecret 接入申请凭据（密文，用于向主节点证明申请归属）。
	KVKeyApplySecret = `apply_secret`
	// KVKeyApplyStatus 最近一次已知的申请状态（明文，仅用于界面展示）。
	KVKeyApplyStatus = `apply_status`
	// KVKeyMaster 已接入的主节点访问地址（明文）。
	//
	// 地址不是凭据：它只是「我的主节点在哪」，泄漏不构成接管；
	// API Key 才是凭据，所以两者分开存，地址明文便于排障时直接查库确认。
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

// VerifyReason 节点 API Key 校验的结论。
//
// 放在模型层的原因：鉴权中间件（middleware.NodeTokenAuth）要按结论区分失败原因，
// 而 middleware 不应依赖 service 包；这里承载的是「校验结论」这一协议语义。
//
// 三种失败必须分开：没带 Key 属调用方实现问题，未接入是本机还没完成审批，
// 不匹配则是双方 Key 不同步（节点被删除后重新接入，或把别的节点的 Key 拿来用）。
type VerifyReason int

const (
	// VerifyOK 凭据正确
	VerifyOK VerifyReason = iota
	// VerifyNoToken 请求未携带 API Key
	VerifyNoToken
	// VerifyNotJoined 本机未接入任何主节点（申请未通过或凭据读取失败）
	VerifyNotJoined
	// VerifyMismatch API Key 与本机保存的不一致，或其内嵌节点 ID 与本机不符
	VerifyMismatch
)

// String 返回结论的中文描述（直接用作日志字段值）。
func (r VerifyReason) String() string {
	switch r {
	case VerifyOK:
		return `通过`
	case VerifyNoToken:
		return `请求未携带节点 API Key`
	case VerifyNotJoined:
		return `本机尚未通过主节点接入审批`
	default:
		return `API Key 无效或与本机节点 ID 不匹配`
	}
}
