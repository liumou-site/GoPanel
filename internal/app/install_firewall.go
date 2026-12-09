// install_firewall.go 安装服务时自动放行面板访问端口（-install 流程的一步）。
//
// 背景：面板装在有防火墙的机器上时，服务启动成功但外部访问不通——入站端口
// 被拦，而「装完打不开」的排查往往绕很远。安装流程在服务启动后自动做一次
// 「放行面板端口」：在已启用的防火墙实现（firewalld / ufw / nftables /
// iptables 择一）上补一条入站 allow 规则。
//
// 刻意做成尽力而为、绝不阻断安装：
//   - 端口解析失败回退默认值（-install 刻意排在完整启动链路之前，
//     配置损坏也要能装）；
//   - 未检测到防火墙 / 防火墙未启用 / 实现不支持规则管理 → 说明原因后跳过；
//   - 命令执行失败（权限不足、firewall-cmd 异常等）→ 告警并继续；
//   - 幂等：规则已存在（重装 / 升级场景）不重复写入。
//
// 与运行期防火墙页的关系：这里只补一条入站 allow 规则（带固定备注，方便在
// 规则列表里认出来），不接管防火墙管理，用户后续在页面上的增删不受影响。
package app

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// installOut 安装期输出目标（包级变量供单测替换，捕获提示文案）。
var installOut io.Writer = os.Stdout

// defaultPanelPort 配置不可读时的兜底端口（与 install.sh 及内置默认值一致）。
const defaultPanelPort = 12395

// installRuleRemark 安装时写入的放行规则备注（规则列表里认出这条规则的依据）。
const installRuleRemark = `GoPanel 面板端口（安装时自动放行）`

// resolvePanelPort 解析面板监听端口（安装期尽力而为）：环境变量 / 配置文件 /
// 内置默认值的常规优先级不变，但这里不要求配置可用——读不到、解析失败或
// 端口非法一律回退默认值，不影响安装。
func resolvePanelPort() int {
	cfg, err := config.Load(resolveConfigFile(""))
	if err != nil || cfg == nil {
		return defaultPanelPort
	}
	if p := cfg.Server.Port; p >= 1 && p <= 65535 {
		return p
	}
	return defaultPanelPort
}

// firewallPortManager 安装期放行用到的最小能力集（探测归属 + 查重 + 放行）。
// 刻意不直接用 firewallsvc.Manager：其接口含未导出方法，包外无法实现，
// 单测将无法替换；真实 Manager 隐式满足本接口。
type firewallPortManager interface {
	Kind() firewallsvc.Backend
	List(q *firewallsvc.RuleQuery) ([]*firewalldata.Rule, error)
	Add(opt *firewallsvc.CreateRuleOption) error
}

// detectBackend 探测本机防火墙并返回可管理的实现。
// 未检测到实现、实现未启用（当前无入站拦截，无需放行）或不支持规则管理
// 时返回错误，由调用方把原因讲给用户。
func detectBackend(runner *firewallsvc.Runner) (firewallPortManager, error) {
	status := firewallsvc.NewDetector(runner).Detect()
	if !status.Available || strings.Compare(status.Backend, ``) == 0 || strings.Compare(status.Backend, string(firewallsvc.BackendNone)) == 0 {
		return nil, fmt.Errorf(`%s`, status.Message)
	}
	if !status.Enabled {
		return nil, fmt.Errorf(`%s 未启用，当前无入站拦截`, status.Backend)
	}
	if !status.Supported {
		return nil, fmt.Errorf(`%s 不支持规则管理（%s）`, status.Backend, status.Message)
	}
	return firewallsvc.NewBackend(runner, status.Backend)
}

// installDetectBackend 包级变量供单测替换（探测会执行真实命令）。
var installDetectBackend = detectBackend

// openPanelPort 检测本机防火墙并放行面板端口。任何失败都以提示收场，
// 不向调用方返回错误——安装不因防火墙命令的问题而失败。
func openPanelPort() {
	port := resolvePanelPort()
	impl, err := installDetectBackend(firewallsvc.NewRunner())
	if err != nil {
		installFirewallSay(port, `跳过防火墙配置：%v`, err)
		return
	}
	portStr := strconv.Itoa(port)
	// 幂等检查：重装 / 升级时规则往往已存在；查询复用规则页同一套筛选器，
	// 单端口 / 范围 / 列表写法都能命中
	rules, err := impl.List(&firewallsvc.RuleQuery{
		Action:    string(firewallsvc.ActionAllow),
		Direction: string(firewallsvc.DirectionIn),
		Protocol:  `tcp`,
		Port:      portStr,
	})
	if err != nil {
		installFirewallSay(port, `防火墙规则查询失败（%s）：%v，跳过放行`, impl.Kind(), err)
		return
	}
	if len(rules) > 0 {
		installFirewallSay(port, `端口已在防火墙放行（%s），跳过`, impl.Kind())
		return
	}
	if err := impl.Add(&firewallsvc.CreateRuleOption{
		Action:    string(firewallsvc.ActionAllow),
		Direction: string(firewallsvc.DirectionIn),
		Protocol:  `tcp`,
		Port:      portStr,
		Remark:    installRuleRemark,
	}); err != nil {
		installFirewallWarn(port, `防火墙放行失败（%s）：%v；如外部无法访问请手动放行`, impl.Kind(), err)
		return
	}
	installFirewallSay(port, `已在防火墙（%s）放行面板端口`, impl.Kind())
}

// installFirewallSay 安装期防火墙步骤的常规输出：stdout 给安装者，service.log 留痕。
func installFirewallSay(port int, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(installOut, "防火墙（端口 %d）：%s\n", port, msg)
	logger.ServiceInfo(`安装期防火墙配置`, zap.Int(`port`, port), zap.String(`result`, msg))
}

// installFirewallWarn 安装期防火墙步骤的告警输出（不影响安装结果）。
func installFirewallWarn(port int, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintf(installOut, "防火墙（端口 %d）告警：%s\n", port, msg)
	logger.ServiceWarn(`安装期防火墙配置异常`, zap.Int(`port`, port), zap.String(`detail`, msg))
}
