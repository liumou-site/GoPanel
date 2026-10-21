// agent.go 与受管节点的通信层：状态探测、配置推送、性能指标拉取。
//
// 从 hostnode.go 拆出的原因：所有这些函数共享同一件事——「带节点令牌访问
// /api/agent/*」，协议细节（路径拼接、令牌头、信封解包、不可达语义）应当只有一处。
// hostnode.go 只保留节点域自身的 CRUD、令牌签发与监控编排。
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

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
	sysinfosvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysinfo"
)

// agentTimeout 单次节点调用超时。
const agentTimeout = 10 * time.Second

// errNodeUnreachable 节点不可达 / 拒绝服务（网络失败、非 200）。
//
// 单独成错的原因：探测语义里「连不上」等于离线（要回写状态），
// 而「令牌解密失败」是本机配置问题（不回写、直接报错）——两者必须区分。
var errNodeUnreachable = errors.New(`节点不可达`)

// agentEnvelope 节点 agent 接口的统一响应信封（与 response.Body 同形）。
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

// agentGet 带节点令牌 GET 节点 agent 接口，并把信封里的 data 解到 out。
//
// 失败语义：网络失败与非 200 一律包装成 errNodeUnreachable（调用方据此判离线）；
// 令牌解密失败与报文解析失败原样返回（本机或协议问题，不是「节点离线」）。
func agentGet(node *hostnodedata.HostNode, path string, out any) error {
	apiKey, err := DecryptAPIKey(node.ApiKey)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: agentTimeout}
	target := strings.TrimRight(node.Address, `/`) + nodeagentdata.APIPrefix + path
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set(nodeagentdata.HeaderAPIKey, apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf(`%w: %v`, errNodeUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(`%w: HTTP %d`, errNodeUnreachable, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	envelope := agentEnvelope{}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	return json.Unmarshal(envelope.Data, out)
}

// agentPost 带节点令牌 POST 节点 agent 接口，并把信封里的 data 解到 out（out 可为 nil）。
//
// 与 agentGet 的差别：这里**不把网络失败包装成 errNodeUnreachable**——
// 下发指令的调用方要的是「这台到底怎么失败的」，原样带出错误更有诊断价值。
func agentPost(node *hostnodedata.HostNode, path string, payload any, out any) error {
	apiKey, err := DecryptAPIKey(node.ApiKey)
	if err != nil {
		return err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: agentTimeout}
	target := strings.TrimRight(node.Address, `/`) + nodeagentdata.APIPrefix + path
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set(nodeagentdata.HeaderAPIKey, apiKey)
	req.Header.Set(`Content-Type`, `application/json`)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(`节点返回 HTTP %d`, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	envelope := agentEnvelope{}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	return json.Unmarshal(envelope.Data, out)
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
	if getErr := agentGet(node, `/status`, &remote); getErr != nil {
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
func fetchMetrics(node *hostnodedata.HostNode) (*sysinfosvc.Metrics, error) {
	metrics := sysinfosvc.Metrics{}
	if err := agentGet(node, `/metrics`, &metrics); err != nil {
		return nil, err
	}
	return &metrics, nil
}

// PushConfig 按 uuid 向节点推送配置文件（令牌在服务内解密）。
//
// 请求体类型与子节点解析端共用 model/nodeagent.ConfigPush，协议单点定义。
func (s *Service) PushConfig(uuid string, push nodeagentdata.ConfigPush) error {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return err
	}
	return agentPost(node, `/config`, push, nil)
}
