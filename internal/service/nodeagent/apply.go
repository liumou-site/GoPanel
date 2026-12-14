// apply.go 接入申请与审批结果领取（子节点侧）。
//
// 流程：
//
//	PUT /api/nodeagent/self（只填主节点地址）
//	  → 本机生成 request_id + secret（明文只在本机与主节点之间传递）
//	  → POST <master>/api/agent/apply 提交申请
//	  → 主节点管理员同意/拒绝
//	  → GET  <master>/api/agent/apply/<apply_uuid>（带 X-Apply-Secret）
//	  → approved 时领取专属 API Key，落库并与本机节点 UUID 绑定
package nodeagent

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/netaddr"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

const (
	// applyTimeout 单次申请/轮询调用超时。
	applyTimeout = 10 * time.Second
	// applyMaxBody 响应体上限（申请与状态响应都很小）。
	applyMaxBody = 8 << 10
	// applyIDBytes request_id 随机字节数。
	applyIDBytes = 16
	// applySecretBytes 申请凭据随机字节数（32 字节 → 64 位十六进制）。
	applySecretBytes = 32
)

// applyEnvelope 主节点统一响应信封（与 response.Response 同形）。
type applyEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// RequestJoin 向主节点提交（或重复提交）接入申请。
//
// 幂等：本机已保存 request_id + secret 时复用同一张申请，只刷新自报信息。
// 主节点暂不可达时返回错误——地址已保存，调用方可以稍后重试。
func (s *Service) RequestJoin(master, address string) (*nodeagentdata.JoinResult, error) {
	master = strings.TrimRight(strings.TrimSpace(master), `/`)
	if strings.Compare(master, ``) == 0 {
		return nil, berrors.ErrInvalidInput
	}
	requestId, applySecret, err := s.ensureApplyCredentials()
	if err != nil {
		return nil, err
	}
	if strings.Compare(address, ``) == 0 {
		address = s.SelfAddress(master)
	}
	report := nodeagentdata.ApplyReport{
		RequestId: requestId,
		Secret:    applySecret,
		Hostname:  Hostname(),
		Address:   address,
		Version:   Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	body, err := json.Marshal(report) // #nosec G117 -- Secret 为加入申请的一次性凭据，协议要求随请求体上行；不落盘、不写日志
	if err != nil {
		return nil, err
	}
	target := master + nodeagentdata.APIPrefix + `/apply`
	raw, err := s.doJSON(http.MethodPost, target, body, ``)
	if err != nil {
		return nil, err
	}
	result := &nodeagentdata.ApplyResult{}
	if err := json.Unmarshal(raw, result); err != nil {
		return nil, fmt.Errorf(`主节点申请响应解析失败: %v`, err)
	}
	if strings.Compare(result.Uuid, ``) == 0 {
		return nil, fmt.Errorf(`主节点未返回申请 ID`)
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyApplyUuid, result.Uuid, `text`); err != nil {
		return nil, err
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyApplyStatus, result.Status, `text`); err != nil {
		return nil, err
	}
	return &nodeagentdata.JoinResult{
		Applied:   true,
		Status:    result.Status,
		ApplyUuid: result.Uuid,
	}, nil
}

// RefreshApply 轮询最近一次申请的审批结果；approved 时领取并保存 API Key。
//
// 没有进行中的申请时返回 nil（不视为错误）：面板「本机接入」据此展示空状态。
func (s *Service) RefreshApply() (*nodeagentdata.ApplyState, error) {
	master, err := s.Master()
	if err != nil || strings.Compare(master, ``) == 0 {
		return nil, err
	}
	applyUuid := s.kvString(nodeagentdata.KVKeyApplyUuid)
	if strings.Compare(applyUuid, ``) == 0 {
		return nil, nil
	}
	applySecret, err := s.applySecret()
	if err != nil || strings.Compare(applySecret, ``) == 0 {
		return nil, err
	}
	target := master + nodeagentdata.APIPrefix + `/apply/` + url.PathEscape(applyUuid)
	raw, err := s.doJSON(http.MethodGet, target, nil, applySecret)
	if err != nil {
		return nil, err
	}
	state := &nodeagentdata.ApplyState{}
	if err := json.Unmarshal(raw, state); err != nil {
		return nil, fmt.Errorf(`主节点审批结果解析失败: %v`, err)
	}
	if strings.Compare(state.Status, ``) != 0 {
		if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyApplyStatus, state.Status, `text`); err != nil {
			return nil, err
		}
	}
	if strings.Compare(state.Status, `approved`) == 0 && strings.Compare(state.ApiKey, ``) != 0 {
		if err := s.saveAPIKey(state.NodeUuid, state.ApiKey); err != nil {
			return nil, fmt.Errorf(`保存主节点下发的 API Key 失败: %v`, err)
		}
	}
	return state, nil
}

// ensureApplyCredentials 读取（或首次生成）本机申请凭据。
func (s *Service) ensureApplyCredentials() (requestId, applySecret string, err error) {
	// request_id 与 apply_uuid 分开存：前者本机生成、永不改变；后者由主节点分配。
	requestId = s.kvString(nodeagentdata.KVKeyRequestId)
	if strings.Compare(requestId, ``) == 0 {
		requestId, err = randomHex(applyIDBytes)
		if err != nil {
			return ``, ``, err
		}
		if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyRequestId, requestId, `text`); err != nil {
			return ``, ``, err
		}
	}
	if applySecret, err = s.applySecret(); err != nil {
		return ``, ``, err
	}
	if strings.Compare(applySecret, ``) == 0 {
		applySecret, err = randomHex(applySecretBytes)
		if err != nil {
			return ``, ``, err
		}
		stored, encErr := secret.Encrypt(applySecret, secret.ContextNodeAgentApply)
		if encErr != nil {
			return ``, ``, encErr
		}
		if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyApplySecret, stored, `text`); err != nil {
			return ``, ``, err
		}
	}
	return requestId, applySecret, nil
}

// applySecret 读取本机申请凭据明文。
func (s *Service) applySecret() (string, error) {
	stored, ok, err := s.kv.GetValue(nodeagentdata.KVType, nodeagentdata.KVKeyApplySecret)
	if err != nil || !ok {
		return ``, err
	}
	return secret.Decrypt(stored, secret.ContextNodeAgentApply)
}

// doJSON 调用主节点接口并解出信封 data；非 200 时尽量带出后端 message。
func (s *Service) doJSON(method, target string, body []byte, applySecret string) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set(`Content-Type`, `application/json`)
	}
	if strings.Compare(applySecret, ``) != 0 {
		req.Header.Set(nodeagentdata.HeaderApplySecret, applySecret)
	}
	client := &http.Client{Timeout: applyTimeout}
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		return nil, fmt.Errorf(`连接主节点失败: %v`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, applyMaxBody))
	if err != nil {
		return nil, err
	}
	envelope := applyEnvelope{}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf(`主节点响应解析失败: %v`, err)
	}
	if resp.StatusCode != http.StatusOK || envelope.Code != http.StatusOK {
		if msg := strings.TrimSpace(envelope.Message); strings.Compare(msg, ``) != 0 {
			return nil, fmt.Errorf(`主节点拒绝: %s`, msg)
		}
		return nil, fmt.Errorf(`主节点返回 HTTP %d`, resp.StatusCode)
	}
	return envelope.Data, nil
}

// randomHex 生成 n 字节随机数的十六进制串。
func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return ``, err
	}
	return hex.EncodeToString(buf), nil
}

// SelfAddress 推断「主节点访问本机面板」的地址。
//
// 顺序：显式配置的站点地址（域名 / 反代部署，site_url）优先——那种场景下
// 网卡 IP 拼出来的地址一律不通；否则向主节点地址做 UDP 拨号取本机出口 IP，
// 拼上面板监听端口。都推不出来时返回空串（由主节点管理员补录地址）。
func (s *Service) SelfAddress(master string) string {
	if site := strings.TrimRight(strings.TrimSpace(selfSiteURL()), `/`); strings.Compare(site, ``) != 0 {
		return site
	}
	host := outboundIP(master)
	if strings.Compare(host, ``) == 0 {
		hosts := netaddr.Hosts()
		if len(hosts) > 0 {
			host = hosts[0]
		}
	}
	if strings.Compare(host, ``) == 0 {
		return ``
	}
	port := selfPort()
	return fmt.Sprintf(`http://%s:%d`, host, port)
}

// selfSiteURL 显式配置的站点地址（域名 / 反代部署的对外地址）。
// 读不到配置时返回空串——按网卡地址推断，不算错误。
func selfSiteURL() string {
	cfg, err := config.Load(``)
	if err != nil || cfg == nil {
		return ``
	}
	return cfg.Server.SiteURL
}

// selfPort 面板监听端口：配置读不到时用内置默认端口。
func selfPort() int {
	cfg, err := config.Load(``)
	if err != nil || cfg == nil || cfg.Server.Port <= 0 {
		return config.DefaultPort
	}
	return cfg.Server.Port
}

// outboundIP 取「到 master 走哪块网卡」的本机 IPv4：UDP 拨号不真的发包，
// 内核选完路由就能从本地地址读出来；失败返回空串。
func outboundIP(master string) string {
	host := master
	if parsed, err := url.Parse(master); err == nil && strings.Compare(parsed.Host, ``) != 0 {
		host = parsed.Host
	}
	if !strings.Contains(host, `:`) {
		host = net.JoinHostPort(host, `80`)
	}
	conn, err := net.DialTimeout(`udp`, host, 3*time.Second)
	if err != nil {
		return ``
	}
	defer func() { _ = conn.Close() }()
	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || local.IP == nil || local.IP.IsLoopback() || local.IP.IsUnspecified() {
		return ``
	}
	if v4 := local.IP.To4(); v4 != nil {
		return v4.String()
	}
	return ``
}
