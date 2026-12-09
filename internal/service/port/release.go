package port

// 端口一键放行：端口详情页的「放行」动作。
//
// 复用的判定与下发都在防火墙模块里（探测实现 / 权限校验 / 幂等查询 / 规则写入），
// 这里只做端口域特有的事：查重口径与端口列表的「放行状态」保持一致——
// 列表说「已放行」的端口，点放行不该再叠一条重复规则；列表说「未放行」的，
// 放行后必须能立刻反映成「已放行」。
//
// 注意：来源地址不写死。规则里的 source 字段传空即「任意来源」，具体落到
// firewalld zone / ufw allow / iptables / nftables 由各自实现决定（见
// service/firewall 各后端的 Add），端口模块不参与。

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	"cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// 放行失败的原因（handler 据此给出可操作的提示）。
var (
	// ErrNoFirewall 未检测到可用防火墙实现。
	ErrNoFirewall = errors.New(`no firewall`)
	// ErrUnsupported 当前防火墙实现不支持规则管理。
	ErrUnsupported = errors.New(`firewall unsupported`)
	// ErrPortInvalid 端口 / 协议不合法。
	ErrPortInvalid = errors.New(`invalid port`)
)

// ReleaseResult 放行结果
type ReleaseResult struct {
	Port     int    `json:"port"`     // 放行的端口号
	Protocol string `json:"protocol"` // 协议 tcp / udp
	Backend  string `json:"backend"`  // 实际下发的防火墙实现
	Existed  bool   `json:"existed"`  // 是否已有放行规则（true 表示本次未重复下发）
	Message  string `json:"message"`  // 结果说明（直接展示给用户）
}

// releaseRemark 一键放行写入的规则备注（规则列表里认得出这条规则的来源）。
const releaseRemark = `GoPanel 端口监控一键放行`

// portFirewallProbe 放行用到的防火墙能力（三个方法），包级变量供单测替换。
// 真实实现直接转发给防火墙服务；替换后单测不发真实命令。
type portFirewallProbe struct {
	status func() (*firewalldata.Status, *firewalldata.Environment, error)
	list   func(backend string, q *firewall.RuleQuery) ([]*firewalldata.Rule, error)
	add    func(opt *firewall.CreateRuleOption) error
}

var firewallPortProbe = &portFirewallProbe{
	status: func() (*firewalldata.Status, *firewalldata.Environment, error) {
		return firewall.FirewallSvc.Status()
	},
	list: func(backend string, q *firewall.RuleQuery) ([]*firewalldata.Rule, error) {
		return firewall.FirewallSvc.ListRules(backend, q)
	},
	add: func(opt *firewall.CreateRuleOption) error {
		// 后端交给防火墙服务自己探测：面板当前生效实现就是用户看到的那个
		return firewall.FirewallSvc.AddRule(``, opt)
	},
}

// Release 放行单个监听端口（入站 allow），已放行时幂等返回。
//
// 前置条件（不满足直接返回错误，不下发任何命令）：
//   - 端口 1~65535、协议为 tcp / udp；
//   - 存在可管理的防火墙实现；
//   - 当前进程有写权限（由防火墙模块在执行前二次校验）。
func (s *PortService) Release(protocol string, portNum int) (*ReleaseResult, error) {
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	if portNum <= 0 || portNum > 65535 {
		return nil, ErrPortInvalid
	}
	if strings.Compare(protocol, ``) == 0 {
		protocol = string(ProtocolTCP)
	}
	if !strings.EqualFold(protocol, string(ProtocolTCP)) && !strings.EqualFold(protocol, string(ProtocolUDP)) {
		return nil, ErrPortInvalid
	}

	status, _, err := firewallPortProbe.status()
	if err != nil {
		return nil, err
	}
	if status == nil || !status.Available || strings.Compare(status.Backend, ``) == 0 ||
		strings.Compare(status.Backend, string(firewall.BackendNone)) == 0 {
		return nil, ErrNoFirewall
	}
	if !firewall.IsSupported(status.Backend) {
		return nil, ErrUnsupported
	}

	result := &ReleaseResult{Port: portNum, Protocol: protocol, Backend: status.Backend}
	// 防火墙没启用时规则落不到运行态，但持久化配置里加上也无害：
	// 用户之后开启防火墙即可生效，因此不做拦截，只在提示里说明。
	portStr := strconv.Itoa(portNum)
	existed, err := s.releaseExisted(status.Backend, portStr, protocol)
	if err != nil {
		return nil, err
	}
	if existed {
		result.Existed = true
		result.Message = fmt.Sprintf(`端口 %d/%s 已在防火墙（%s）放行，无需重复添加`, portNum, protocol, status.Backend)
		return result, nil
	}
	if err := firewallPortProbe.add(&firewall.CreateRuleOption{
		Action:    string(firewall.ActionAllow),
		Direction: string(firewall.DirectionIn),
		Protocol:  protocol,
		Port:      portStr,
		Remark:    releaseRemark,
	}); err != nil {
		return nil, err
	}
	result.Message = fmt.Sprintf(`已在防火墙（%s）放行端口 %d/%s`, status.Backend, portNum, protocol)
	if !status.Enabled {
		result.Message += `；注意防火墙当前未启用，规则将在启用后生效`
	}
	return result, nil
}

// releaseExisted 判断该端口是否已有生效的入站放行规则。
// 查重口径与端口列表的放行状态一致（同一套 matchRules / portFirewallState），
// 避免「页面显示已放行、点放行又加一条」的重复规则。
func (s *PortService) releaseExisted(backend, portStr, protocol string) (bool, error) {
	rules, err := firewallPortProbe.list(backend, &firewall.RuleQuery{
		Action:    string(firewall.ActionAllow),
		Direction: string(firewall.DirectionIn),
		Protocol:  protocol,
		Port:      portStr,
	})
	if err != nil {
		return false, err
	}
	portNum, _ := strconv.Atoi(portStr)
	state, _ := portFirewallState(matchRules(rules, portNum, protocol))
	return strings.Compare(state, fwAllowed) == 0, nil
}
