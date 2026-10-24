// Package nodeagent 子节点侧业务：接入申请 + API Key 保管 + agent 协议应答 + 配置推送落盘。
//
// 与 hostnode（主节点侧）的分工见 internal/model/nodeagent/model.go。
// 本包只服务「本机被别人管」这一件事，不感知其它节点的存在。
package nodeagent

import (
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/repository/kv"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
	upgradesvc "cnb.cool/liumou178/GoPanel/internal/service/upgrade"
)

// tokenCacheTTL 凭据的内存缓存时长。
//
// 反代链路上每个请求都要校验 API Key，逐次「查库 + 解密」没有必要；
// 写入/清除凭据时立即失效缓存，因此最长只会滞后 TTL 生效。
const tokenCacheTTL = 10 * time.Second

// Service 子节点侧服务。
type Service struct {
	kv *kv.Repo // KV 仓储（接入凭据存放于 nging_kv）

	mu       sync.Mutex
	apiKey   string    // 缓存的本机 API Key 明文（空串表示未接入）
	nodeUuid string    // 缓存的本机节点 UUID（Key 与其绑定）
	cacheAt  time.Time // 缓存写入时间

	// 出站隧道（反向通道）状态：见 tunnel.go。
	tunnelMu   sync.Mutex
	engine     *gin.Engine // 本机路由引擎（进程内执行 agent 请求）
	port       int         // 本机 API 监听端口（WS 桥回环拨号）
	tunnelConn *nodetunnelsvc.Conn
	tunnelOnce sync.Once

	// applyOnce 审批结果后台轮询的单例守卫（见 apply_watch.go）。
	applyOnce sync.Once
}

// New 创建子节点侧服务。
func New() *Service { return &Service{kv: kv.New()} }

// Status agent 运行信息（/api/agent/status）。
func (s *Service) Status() nodeagentdata.StatusView {
	return nodeagentdata.StatusView{
		Version: Version(),
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
	}
}

// Hello 握手信息（/api/agent/hello）。
func (s *Service) Hello() nodeagentdata.HelloView {
	status := s.Status()
	apiKey, nodeUuid, _ := s.currentAPIKey()
	_ = apiKey // 握手不回传凭据，只用节点 UUID 表明身份
	return nodeagentdata.HelloView{
		Uuid:     nodeUuid,
		Hostname: Hostname(),
		Version:  status.Version,
		OS:       status.OS,
		Arch:     status.Arch,
		Protocol: nodeagentdata.ProtocolVersion,
	}
}

// Metrics 本机实时性能指标（/api/agent/metrics）。
//
// 直接复用面板自身的采集实现，保证「主节点看到的节点指标」与「节点自己
// 仪表盘上的指标」同源同口径；采集缓存（2 秒）也顺带复用，主节点的采样
// 频率不会给节点带来额外负担。
func (s *Service) Metrics() *sysinfosvc.Metrics {
	return sysinfosvc.SysInfoSvc.Metrics()
}

// Self 本机接入状态（面板「本机接入」面板展示；不回传 API Key 明文）。
func (s *Service) Self() (*nodeagentdata.SelfView, error) {
	apiKey, nodeUuid, err := s.currentAPIKey()
	if err != nil {
		return nil, err
	}
	master, err := s.Master()
	if err != nil {
		return nil, err
	}
	hello := s.Hello()
	status := s.kvString(nodeagentdata.KVKeyApplyStatus)
	if apiKey != `` && status == `` {
		// 已拿到 Key 但状态残留为空（例如旧版本升级上来）：按已通过处理
		status = `approved`
	}
	return &nodeagentdata.SelfView{
		Configured:  apiKey != ``,
		Master:      master,
		NodeUuid:    nodeUuid,
		ApplyUuid:   s.kvString(nodeagentdata.KVKeyApplyUuid),
		ApplyStatus: status,
		Hostname:    hello.Hostname,
		Version:     hello.Version,
		OS:          hello.OS,
		Arch:        hello.Arch,
		Protocol:    hello.Protocol,
	}, nil
}

// Joined 本机是否已被上级面板纳管（已领到与节点 UUID 绑定的专属 API Key）。
//
// 供「最多两级节点」约束使用：已成为子节点的面板不再受理其他节点的加入申请。
// 只填了主节点地址（申请中）不算——此刻还没被任何人纳管，仍可能作为主节点使用。
// 读库失败按「未接入」处理：判定失败不应把主节点功能一起锁死。
func (s *Service) Joined() bool {
	apiKey, _, err := s.currentAPIKey()
	return err == nil && apiKey != ``
}

// kvString 读取 KV 明文值；读不到或出错时返回空串（状态展示用途）。
func (s *Service) kvString(key string) string {
	value, ok, err := s.kv.GetValue(nodeagentdata.KVType, key)
	if err != nil || !ok {
		return ``
	}
	return strings.TrimSpace(value)
}

// Version 面板（即 agent）版本号；与「关于」页展示口径一致。
// 取不到时返回 unknown，不猜值。
func Version() string {
	if about := upgradesvc.UpgradeSvc.About(); about.Version != `` {
		return about.Version
	}
	return `unknown`
}

// Hostname 本机主机名；读取失败返回 unknown（不阻断协议应答）。
func Hostname() string {
	name, err := os.Hostname()
	if err != nil || name == `` {
		return `unknown`
	}
	return name
}
