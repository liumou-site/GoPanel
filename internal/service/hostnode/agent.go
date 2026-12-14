// agent.go 与受管节点的通信层：状态探测、性能指标拉取、指令下发。
//
// 从 hostnode.go 拆出的原因：所有这些函数共享同一件事——「带节点令牌访问
// /api/agent/*」，协议细节（路径拼接、令牌头、信封解包、不可达语义）应当只有一处。
// hostnode.go 只保留节点域自身的 CRUD、令牌签发与监控编排。
//
// 双通道：**直连优先**——默认拨号节点登记地址（可直达时延迟最低、不占用
// 隧道带宽）；直连网络失败且节点存在反向隧道时改走隧道兜底（NAT / 防火墙
// 场景登记地址不可达，隧道是唯一通路）。隧道在握手阶段已完成令牌校验，
// 故隧道内不携带 API Key 头，路径语义与直连完全一致。
package hostnode

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
	sysinfosvc "cnb.cool/liumou178/GoPanel/internal/service/sysinfo"
)

// agentTimeout 单次节点调用超时。
const agentTimeout = 10 * time.Second

// errNodeUnreachable 节点不可达 / 拒绝服务（网络失败、非 200）。
//
// 单独成错的原因：探测语义里「连不上」等于离线（要回写状态），
// 而「令牌解密失败」是本机配置问题（不回写、直接报错）——两者必须区分。
var errNodeUnreachable = errors.New(`节点不可达`)

// agentEnvelope 节点 agent 接口的统一响应信封（与 response.Response 同形）。
type agentEnvelope struct {
	Code int             `json:"code"` // 业务码
	Data json.RawMessage `json:"data"` // 业务数据
}

// agentStatusResponse 节点 /api/agent/status 的 data。
type agentStatusResponse struct {
	Version string `json:"version"` // agent 版本号
	OS      string `json:"os"`      // 节点操作系统
	Arch    string `json:"arch"`    // 节点系统架构
}

// doAgent 带节点令牌访问节点 agent 接口（GET 或 POST），并把信封里的 data 解到 out。
//
// 参数见 hostnodedata.AgentRequest：wrapUnreachable 控制网络失败的自由度
// （探测用 true，指令下发用 false）——true 时网络失败与非 200 一律包装成
// errNodeUnreachable（调用方据此判离线），false 时错误原样返回。
// 令牌解密失败与报文解析失败（本机或协议问题）在两种模式下都不包装。
//
// 通道选择：直连优先，直连失败且有活跃反向隧道时经隧道兜底（见 roundTrip）。
func (s *Service) doAgent(call *hostnodedata.AgentRequest) error {
	apiKey, err := DecryptAPIKey(call.Node.ApiKey)
	if err != nil {
		return err
	}
	var body io.Reader
	contentType := ``
	if call.Payload != nil {
		encoded, err := json.Marshal(call.Payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
		contentType = `application/json`
	}
	target := strings.TrimRight(call.Node.Address, `/`) + nodeagentdata.APIPrefix + call.Path
	req, err := http.NewRequest(call.Method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set(nodeagentdata.HeaderAPIKey, apiKey)
	if strings.Compare(contentType, ``) != 0 {
		req.Header.Set(`Content-Type`, contentType)
	}
	resp, err := s.roundTrip(call.Node, req)
	if err != nil {
		if call.WrapUnreachable {
			return fmt.Errorf(`%w: %v`, errNodeUnreachable, err)
		}
		return err
	}
	if resp == nil {
		return errNodeUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		if call.WrapUnreachable {
			return fmt.Errorf(`%w: HTTP %d`, errNodeUnreachable, resp.StatusCode)
		}
		return fmt.Errorf(`节点返回 HTTP %d`, resp.StatusCode)
	}
	if call.Out == nil {
		return nil
	}
	envelope := agentEnvelope{}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	return json.Unmarshal(envelope.Data, call.Out)
}

// roundTrip 实际发送请求：直连优先（登记地址可直达时延迟最低），直连网络
// 失败且节点存在活跃反向隧道时改走隧道兜底；两条通道都失败时合并报错——
// 「直连 ××；隧道 ××」让排障时能同时看到两条通路各自卡在哪。
func (s *Service) roundTrip(node *hostnodedata.HostNode, req *http.Request) (*http.Response, error) {
	// 请求体先读进内存：直连失败重试隧道时需要重放（agent 请求体都是小 JSON）
	var body []byte
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		body = b
		rewindBody(req, body)
	}
	client := &http.Client{Timeout: agentTimeout}
	resp, err := client.Do(req)
	if err == nil {
		return resp, nil
	}
	conn := s.tunnelConn(node.Uuid)
	if conn == nil {
		return nil, err
	}
	rewindBody(req, body)
	tr := nodetunnelsvc.NewTransport(conn)
	tr.Timeout = agentTimeout
	resp2, err2 := tr.RoundTrip(req)
	if err2 == nil {
		// 兜底成功要留痕：直连问题（防火墙 / 地址漂移）被隧道掩盖时，
		// 没有这行日志就只剩「隧道流量莫名偏高」一类间接线索
		logger.Info(`节点直连失败，经隧道兜底`,
			zap.String(`node_uuid`, node.Uuid), zap.Error(err))
		return resp2, nil
	}
	return nil, fmt.Errorf(`直连 %v；隧道 %v`, err, err2)
}

// rewindBody 重放请求体（直连失败后隧道兜底重试用）。
func rewindBody(req *http.Request, body []byte) {
	if req.Body == nil {
		return
	}
	req.Body = io.NopCloser(strings.NewReader(``))
	if len(body) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	req.ContentLength = int64(len(body))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
}

// tunnelConn 取节点的活跃反向隧道连接（未启用隧道或无连接返回 nil）。
func (s *Service) tunnelConn(uuid string) *nodetunnelsvc.Conn {
	if s.tunnels == nil {
		return nil
	}
	return s.tunnels.Conn(uuid)
}

// agentGet 带节点令牌 GET 节点 agent 接口（网络失败包装为不可达）。
func (s *Service) agentGet(node *hostnodedata.HostNode, path string, out any) error {
	return s.doAgent(&hostnodedata.AgentRequest{
		Node: node, Method: http.MethodGet, Path: path, Out: out, WrapUnreachable: true,
	})
}

// agentPost 带节点令牌 POST 节点 agent 接口（错误原样返回）。
func (s *Service) agentPost(node *hostnodedata.HostNode, path string, payload any, out any) error {
	return s.doAgent(&hostnodedata.AgentRequest{
		Node: node, Method: http.MethodPost, Path: path, Payload: payload, Out: out,
	})
}

// checkEntity 探测节点状态：调用节点 /api/agent/status 并回写数据库。
//
// 返回三元组而不是「状态 + 错误」：
//   - status 是对外结论（online / offline）；
//   - reason 是判为离线的具体原因（网络不可达 / 节点拒绝令牌 / 非 200），
//     周期性巡检据此写出可排障的日志——只报一句「离线」等于什么都没说；
//   - err 只表示**本机侧**问题（令牌解密失败、状态回写失败）。
//
// 三者必须分开：把「节点那台机器不通」和「这台面板自己的配置坏了」混成同一个
// error，排障时无法判断该去修哪一头（一个是登对方机器，一个是查本机密钥）。
func (s *Service) checkEntity(node *hostnodedata.HostNode) (status, reason string, err error) {
	remote := agentStatusResponse{}
	if getErr := s.agentGet(node, `/status`, &remote); getErr != nil {
		if errors.Is(getErr, errNodeUnreachable) {
			return hostnodedata.StatusOffline, getErr.Error(),
				s.markStatus(node, hostnodedata.StatusUpdate{Status: hostnodedata.StatusOffline})
		}
		// 非「不可达」类错误（令牌解密失败 / 报文解析失败）：不回写状态——
		// 本机一次配置故障不该把一台其实在线的节点标成离线
		return ``, ``, getErr
	}
	return hostnodedata.StatusOnline, ``,
		s.markStatus(node, hostnodedata.StatusUpdate{
			Status: hostnodedata.StatusOnline, Version: remote.Version, OS: remote.OS, Arch: remote.Arch,
		})
}

// fetchMetrics 拉取节点实时性能指标（/api/agent/metrics）。
//
// 采集时刻以**主节点接收时间**为准，不用节点上报的时间戳：
// 节点时钟漂移或时区错乱会让历史曲线出现回退与乱序，而监控数据的时序
// 只对「主节点看到它的时刻」负责。
func (s *Service) fetchMetrics(node *hostnodedata.HostNode) (*sysinfosvc.Metrics, error) {
	metrics := sysinfosvc.Metrics{}
	if err := s.agentGet(node, `/metrics`, &metrics); err != nil {
		return nil, err
	}
	return &metrics, nil
}

// AgentGet 带节点令牌 GET 节点 agent 接口（网络失败包装为不可达）。
//
// 对外导出是给需要「在节点侧执行同一份面板能力」的域用的（如体检聚合：
// 主节点逐节点取 /system/check，口径由节点自己那套判定负责）。
// 传入 uuid 而不是实体，是为了不让调用方接触令牌密文。
func (s *Service) AgentGet(uuid, path string, out any) error {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return err
	}
	return s.agentGet(node, path, out)
}

// OnlineNodes 全部在线节点（体检等多节点只读聚合用；离线节点不发起调用）。
func (s *Service) OnlineNodes() ([]*hostnodedata.View, error) {
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	online := onlineNodes(nodes)
	out := make([]*hostnodedata.View, 0, len(online))
	for _, node := range online {
		out = append(out, hostnodedata.NewView(node))
	}
	return out, nil
}
