// termguard.go 宿主机终端访问 IP 白名单（配置文件 [terminal] allow_ips 驱动）。
//
// 安全定位：宿主机终端等价 root Shell，其准入来源必须独立于网页端可变的
// 任何数据（数据库 / API）—— 白名单只存在于配置文件中，登录宿主机 shell
// 修改即可，数秒内热加载生效（见 app/guards_watch.go），网页端不提供修改入口。
// 名单为空按 fail-closed 处理：拒绝所有来源（终端页与 403 提示会引导管理员
// 到配置文件补全名单）。
// 任意来源写法（0.0.0.0 / :: 及对应 /0 网段）不允许加入名单：配置中即使
// 写了也忽略，并在启动日志与终端页给出警告，避免绕过 fail-closed 语义。
package ssh

import (
	"fmt"
	"net"
	"strings"
	"sync"

	"go.uber.org/zap"

	log "cnb.cool/liumou178/GoPanel/internal/log"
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
	entries    []string // 生效配置条目（终端页展示，不含被忽略条目）
	ignored    []string // 被忽略的任意来源条目（终端页警告展示）
	configFile string   // 生效配置文件路径（提示语与终端页展示）
}

// SetTerminalAllowList 注入配置解析出的白名单（启动时调用一次）。
// 空名单合法（= 拒绝所有来源）；任意来源条目（0.0.0.0 / :: 及对应 /0 网段）
// 忽略并告警；条目合法性已由 config.Validate 校验，此处解析失败仍返回错误兜底。
func SetTerminalAllowList(entries []string, configFile string) error {
	rules := make([]terminalIPRule, 0, len(entries))
	effective := make([]string, 0, len(entries))
	ignored := []string{}
	for _, item := range entries {
		entry := strings.TrimSpace(item)
		if isAnySourceEntry(entry) {
			ignored = append(ignored, entry)
			continue
		}
		rule, err := parseTerminalRule(item)
		if err != nil {
			return err
		}
		rules = append(rules, rule)
		effective = append(effective, entry)
	}
	terminalAllow.mu.Lock()
	defer terminalAllow.mu.Unlock()
	terminalAllow.rules = rules
	terminalAllow.entries = effective
	terminalAllow.ignored = ignored
	terminalAllow.configFile = configFile
	if len(ignored) > 0 {
		log.Warn("宿主机终端白名单忽略任意来源条目（0.0.0.0 / :: 不允许加入白名单）",
			zap.Strings("ignored", ignored), zap.String("config_file", configFile))
	}
	return nil
}

// isAnySourceEntry 判断条目是否为「任意来源」写法：未指定地址
// （0.0.0.0 / ::，含 IPv4 映射形态）或基础地址为未指定地址的 /0 网段
// （0.0.0.0/0、::/0）。这类条目等价于放行所有来源，一律忽略。
func isAnySourceEntry(entry string) bool {
	if strings.Contains(entry, `/`) {
		_, ipnet, err := net.ParseCIDR(entry)
		if err != nil {
			return false
		}
		ones, _ := ipnet.Mask.Size()
		return ones == 0 && ipnet.IP.IsUnspecified()
	}
	ip := net.ParseIP(entry)
	return ip != nil && ip.IsUnspecified()
}

// parseTerminalRule 解析白名单条目（单 IP 或 CIDR 网段）。
func parseTerminalRule(item string) (terminalIPRule, error) {
	entry := strings.TrimSpace(item)
	if strings.Compare(entry, ``) == 0 {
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
	if strings.Compare(source, ``) == 0 {
		source = `config.toml`
	}
	if len(terminalAllow.rules) == 0 {
		reason := fmt.Sprintf(`宿主机终端已启用 IP 白名单管控，但 %s 的 [terminal] allow_ips 尚未配置任何有效来源：`+
			`请登录宿主机 shell 修改配置文件（保存后数秒内自动生效，无需重启）`, source)
		if len(terminalAllow.ignored) > 0 {
			reason += fmt.Sprintf(`（条目 %s 为任意来源写法，已被忽略：请改为具体 IP 或网段）`,
				strings.Join(terminalAllow.ignored, `、`))
		}
		return reason
	}
	return fmt.Sprintf(`当前 IP %s 不在宿主机终端白名单内：请登录宿主机 shell 修改 %s 的 [terminal] allow_ips（保存后数秒内自动生效，无需重启）`,
		clientIP, source)
}

// TerminalAllowSnapshot 返回当前生效的白名单条目、被忽略的任意来源条目与
// 配置文件路径（终端页展示用）。
func TerminalAllowSnapshot() (entries, ignored []string, configFile string) {
	terminalAllow.mu.RLock()
	defer terminalAllow.mu.RUnlock()
	return append([]string(nil), terminalAllow.entries...),
		append([]string(nil), terminalAllow.ignored...), terminalAllow.configFile
}
