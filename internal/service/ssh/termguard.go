// termguard.go 宿主机终端访问 IP 白名单（配置文件 [terminal] allow_ips 驱动）。
//
// 安全定位：宿主机终端等价 root Shell，其准入来源必须独立于网页端可变的
// 任何数据（数据库 / API）—— 白名单只存在于配置文件中，登录宿主机 shell
// 修改并重启面板后生效，网页端不提供修改入口。名单为空按 fail-closed
// 处理：拒绝所有来源（终端页与 403 提示会引导管理员到配置文件补全名单）。
package ssh

import (
	"fmt"
	"net"
	"strings"
	"sync"
)

// terminalIPRule 单条白名单规则（单 IP 与 CIDR 网段二选一）。
type terminalIPRule struct {
	single net.IP     // 单 IP 条目
	cidr   *net.IPNet // 网段条目
}

// terminalAllow 进程内白名单状态（启动时注入一次，运行期只读）。
var terminalAllow struct {
	mu         sync.RWMutex
	rules      []terminalIPRule
	entries    []string // 原始配置条目（终端页展示）
	configFile string   // 生效配置文件路径（提示语与终端页展示）
}

// SetTerminalAllowList 注入配置解析出的白名单（启动时调用一次）。
// 空名单合法（= 拒绝所有来源）；条目合法性已由 config.Validate 校验，
// 此处解析失败仍返回错误兜底。
func SetTerminalAllowList(entries []string, configFile string) error {
	rules := make([]terminalIPRule, 0, len(entries))
	for _, item := range entries {
		rule, err := parseTerminalRule(item)
		if err != nil {
			return err
		}
		rules = append(rules, rule)
	}
	terminalAllow.mu.Lock()
	defer terminalAllow.mu.Unlock()
	terminalAllow.rules = rules
	terminalAllow.entries = append([]string(nil), entries...)
	terminalAllow.configFile = configFile
	return nil
}

// parseTerminalRule 解析白名单条目（单 IP 或 CIDR 网段）。
func parseTerminalRule(item string) (terminalIPRule, error) {
	entry := strings.TrimSpace(item)
	if entry == `` {
		return terminalIPRule{}, fmt.Errorf(`终端白名单存在空条目`)
	}
	if strings.Contains(entry, `/`) {
		_, cidr, err := net.ParseCIDR(entry)
		if err != nil {
			return terminalIPRule{}, fmt.Errorf(`终端白名单条目 %q 不是合法 IP 或网段（CIDR）`, item)
		}
		return terminalIPRule{cidr: cidr}, nil
	}
	ip := net.ParseIP(entry)
	if ip == nil {
		return terminalIPRule{}, fmt.Errorf(`终端白名单条目 %q 不是合法 IP 或网段（CIDR）`, item)
	}
	return terminalIPRule{single: ip}, nil
}

// TerminalIPAllowed 判断客户端 IP 是否允许打开宿主机终端。
// 未配置名单时一律拒绝（fail-closed），IP 无法解析同样拒绝。
func TerminalIPAllowed(clientIP string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	terminalAllow.mu.RLock()
	defer terminalAllow.mu.RUnlock()
	if len(terminalAllow.rules) == 0 {
		return false
	}
	for _, rule := range terminalAllow.rules {
		if rule.single != nil && rule.single.Equal(ip) {
			return true
		}
		if rule.cidr != nil && rule.cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// TerminalDenyReason 生成拒绝提示（引导管理员到配置文件修改白名单）。
func TerminalDenyReason(clientIP string) string {
	terminalAllow.mu.RLock()
	defer terminalAllow.mu.RUnlock()
	source := terminalAllow.configFile
	if source == `` {
		source = `config.toml`
	}
	if len(terminalAllow.rules) == 0 {
		return fmt.Sprintf(`宿主机终端已启用 IP 白名单管控，但 %s 的 [terminal] allow_ips 尚未配置任何来源：`+
			`请登录宿主机 shell 修改配置文件并重启面板`, source)
	}
	return fmt.Sprintf(`当前 IP %s 不在宿主机终端白名单内：请登录宿主机 shell 修改 %s 的 [terminal] allow_ips 并重启面板`,
		clientIP, source)
}

// TerminalAllowSnapshot 返回当前生效的白名单条目与配置文件路径（终端页展示用）。
func TerminalAllowSnapshot() (entries []string, configFile string) {
	terminalAllow.mu.RLock()
	defer terminalAllow.mu.RUnlock()
	return append([]string(nil), terminalAllow.entries...), terminalAllow.configFile
}
