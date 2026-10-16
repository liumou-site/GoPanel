// join_register.go 「接入」的第二步：向主节点自报身份，完成自助注册。
//
// 节点注册只能由节点自己执行（不能由主节点添加节点）：保存接入信息
// （SetJoin，写本机 KV）之后，本文件负责带注册令牌调用主节点的
// POST /api/agent/register，把主机名 / 版本 / 平台 / 本机访问地址报上去，
// 主节点校验通过后创建对应的 host_node 记录。
//
// 两个入口共用这里：注册命令（app/nodejoin.go）与面板「本机接入」表单
// （handler SetSelf）。
package nodeagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/netaddr"
)

// registerTimeout 注册调用超时（与主节点 agent 调用的 agentTimeout 对齐）。
const registerTimeout = 10 * time.Second

// registerMaxBody 注册响应体上限（注册响应只有 uuid/name，4 KiB 足够）。
const registerMaxBody = 4 << 10

// registerEnvelope 主节点统一响应信封（与 response.Body 同形）。
type registerEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// RegisterToMaster 向主节点自报身份完成注册。
//
// 必须在 SetJoin 成功之后调用：主节点收到注册后会立即用这枚令牌反向探测
// 本机，KV 里没有令牌会导致探测 401、注册进来的节点第一跳就是离线。
//
// address 为调用方显式指定的本机地址（注册命令 -node-address），空串时
// 由 SelfAddress 推断。主节点暂不可达时返回错误——调用方决定是重试还是
// 仅提示（接入信息已落库，重试语义幂等）。
func (s *Service) RegisterToMaster(master, token, address string) (*nodeagentdata.RegisterResult, error) {
	master = strings.TrimRight(strings.TrimSpace(master), `/`)
	token = strings.TrimSpace(token)
	if master == `` || token == `` {
		return nil, berrors.ErrInvalidInput
	}
	if address == `` {
		address = s.SelfAddress(master)
	}
	report := nodeagentdata.RegisterReport{
		Hostname: Hostname(),
		Address:  address,
		Version:  Version(),
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
	}
	body, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	target := master + nodeagentdata.APIPrefix + `/register`
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(nodeagentdata.HeaderToken, token)
	req.Header.Set(`Content-Type`, `application/json`)
	client := &http.Client{Timeout: registerTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接主节点失败: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, registerMaxBody))
	if err != nil {
		return nil, err
	}
	envelope := registerEnvelope{}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("主节点响应解析失败: %v", err)
	}
	if resp.StatusCode != http.StatusOK || envelope.Code != http.StatusOK {
		if msg := strings.TrimSpace(envelope.Message); msg != `` {
			return nil, fmt.Errorf("主节点拒绝注册: %s", msg)
		}
		return nil, fmt.Errorf("主节点拒绝注册: HTTP %d", resp.StatusCode)
	}
	result := &nodeagentdata.RegisterResult{}
	if len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, result); err != nil {
			return nil, fmt.Errorf("主节点注册结果解析失败: %v", err)
		}
	}
	return result, nil
}

// SelfAddress 推断「主节点访问本机面板」的地址。
//
// 顺序：显式配置的站点地址（域名 / 反代部署，site_url）优先——那种场景下
// 网卡 IP 拼出来的地址一律不通；否则向主节点地址做 UDP 拨号取本机出口 IP，
// 拼上面板监听端口。都推不出来时返回空串（由主节点管理员补录地址）。
func (s *Service) SelfAddress(master string) string {
	if site := strings.TrimRight(strings.TrimSpace(selfSiteURL()), `/`); site != `` {
		return site
	}
	host := outboundIP(master)
	if host == `` {
		hosts := netaddr.Hosts()
		if len(hosts) > 0 {
			host = hosts[0]
		}
	}
	if host == `` {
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
	if parsed, err := url.Parse(master); err == nil && parsed.Host != `` {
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
