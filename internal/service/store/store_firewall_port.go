// store_firewall_port.go 商店应用安装端口与防火墙放行：
// 安装向导按 app.toml [[ports]] 声明渲染端口行，用户逐行选择是否同步在
// 系统防火墙放行（参考 1Panel 安装表单的 allowPort 交互）；安装执行时按
// .env 变量实际值放行（HOST 支持 ${VAR} 安装参数占位）。
package service

import (
	"fmt"
	"strconv"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"

	"go.uber.org/zap"
)

// storeFirewallPort 解析后的放行端口条目
type storeFirewallPort struct {
	Port     int    // 宿主机端口
	Protocol string // tcp / udp
}

// resolveStoreFirewallPorts 把用户勾选的放行端口解析为数值条目：
// HOST 支持 ${VAR} 安装参数占位，先按 .env 变量表插值再去掉空值；
// 非法 / 非数值端口与重复条目直接跳过（端口最终仍以编排为准，放行只是可选项）。
func resolveStoreFirewallPorts(ports []StoreApplyPort, vars map[string]string) []storeFirewallPort {
	out := []storeFirewallPort{}
	seen := map[string]bool{}
	for _, item := range ports {
		if !item.OpenFirewall {
			continue
		}
		host := strings.TrimSpace(RenderStoreTemplate(strings.TrimSpace(item.Host), vars))
		port, err := strconv.Atoi(host)
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(item.Protocol))
		if !strings.EqualFold(protocol, `udp`) {
			protocol = `tcp`
		}
		key := fmt.Sprintf(`%d/%s`, port, protocol)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, storeFirewallPort{Port: port, Protocol: protocol})
	}
	return out
}

// openStorePortsFirewall 安装执行时为选中的端口放行系统防火墙（幂等）。
// 防火墙未启用 / 无可用实现 / 权限不足时跳过并提示，不阻塞安装。
func (s *StoreService) openStorePortsFirewall(ports []storeFirewallPort) string {
	if len(ports) == 0 {
		return ``
	}
	status, _, statusErr := firewallsvc.FirewallSvc.Status()
	if statusErr != nil {
		return fmt.Sprintf(`跳过防火墙放行：状态探测失败（%v）`, statusErr)
	}
	if strings.Compare(status.Backend, ``) == 0 || !status.Enabled || !status.Supported {
		return fmt.Sprintf(`跳过防火墙放行：当前防火墙（%s）未启用或不支持规则管理`,
			orStoreFirewallBackend(status.Backend))
	}
	logs := make([]string, 0, len(ports))
	skipped := make([]string, 0, len(ports))
	for _, item := range ports {
		err := firewallsvc.FirewallSvc.AddRule(``, &firewallsvc.CreateRuleOption{
			Action:   `allow`,
			Protocol: item.Protocol,
			Port:     strconv.Itoa(item.Port),
			Remark:   `商店应用安装自动放行`,
		})
		if err != nil {
			skipped = append(skipped, fmt.Sprintf(`%d/%s 放行失败：%v`, item.Port, item.Protocol, err))
			logger.Warn(`商店应用防火墙放行失败`,
				zap.Int(`port`, item.Port), zap.String(`protocol`, item.Protocol), zap.Error(err))
			continue
		}
		logs = append(logs, fmt.Sprintf(`已放行防火墙端口 %d/%s`, item.Port, item.Protocol))
	}
	if len(skipped) > 0 {
		logs = append(logs, `本次未能全部放行：`+strings.Join(skipped, `；`))
	}
	return strings.Join(logs, "\n")
}

// storeFirewallPortsText 端口条目列表的展示文本（dry-run 计划告警用）
func storeFirewallPortsText(ports []storeFirewallPort) string {
	texts := make([]string, 0, len(ports))
	for _, item := range ports {
		texts = append(texts, fmt.Sprintf(`%d/%s`, item.Port, item.Protocol))
	}
	return strings.Join(texts, `、`)
}

// orStoreFirewallBackend 空实现名时的展示占位
func orStoreFirewallBackend(backend string) string {
	if strings.Compare(strings.TrimSpace(backend), ``) == 0 {
		return `无可用实现`
	}
	return backend
}
