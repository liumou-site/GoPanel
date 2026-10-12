// permission.go 权限与能力检测：先问「能不能做」，再决定「要不要做」。
//
// 防火墙命令全部需要 root（或等价的 capabilities），权限不足时执行只会
// 得到命令报错。因此在执行任何改配置的命令之前先做只读探测，权限不足就
// 不下发命令，直接把「缺什么」告诉用户。
//
// 检测分两层：
//  1. 进程身份：euid 是否为 0；非 root 时按能力位（CapEff）判断是否仍够用；
//  2. 实际读写：用只读命令各读一次运行时规则与持久化配置，
//     能读说明权限真的到位（比只看 uid 可靠，能识别 caps 授予的场景）。
package firewall

import (
	"fmt"
	"os"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// 权限检测结果文案
const (
	permOK       = `权限充足，可读取并修改防火墙规则`
	permReadOnly = `当前进程只能读取防火墙规则，缺少修改规则所需的权限（需要 root 或 CAP_NET_ADMIN）`
	permDenied   = `无法读取防火墙规则，请以 root 运行面板`
)

// 检测规则所需的 Linux capability 位（来自 /proc/self/status 的 CapEff 十六进制位图）
const (
	// capNetAdmin CAP_NET_ADMIN：改防火墙规则的核心能力
	capNetAdmin = 12
	// capSysAdmin CAP_SYS_ADMIN：系统管理能力（保留展示）
	capSysAdmin = 21
)

// permissionHint 补齐权限的方式（随权限结论一并回传给页面）
const permissionHint = `需要 root 或 CAP_NET_ADMIN 能力`

// detectPermission 结合进程身份与只读探测，判定当前是否可执行防火墙命令。
//
// probe 为「读取运行时规则」的只读回调，可为 nil（此时只用身份判定）。
func (s *FirewallService) detectPermission(probe func() []*firewalldata.Rule) *firewalldata.Permission {
	perm := resolvePermission(os.Geteuid(), hasCapability(capNetAdmin), hasCapability(capSysAdmin), probe)
	return perm
}

// resolvePermission 是 detectPermission 的纯函数内核，便于单测覆盖各组合。
//
// 判定顺序：
//  1. root 或持有 CAP_NET_ADMIN → 可读写（身份层面已足够）；
//  2. 否则用只读命令实测：能读到规则说明实际有读权限（只读）；读不到则无权限。
func resolvePermission(euid int, capNet, capSys bool, probe func() []*firewalldata.Rule) *firewalldata.Permission {
	perm := &firewalldata.Permission{
		Euid:        euid,
		IsRoot:      euid == 0,
		CapNetAdmin: capNet,
		CapSysAdmin: capSys,
		Hint:        permissionHint,
	}
	if perm.IsRoot || capNet {
		perm.CanRead = true
		perm.CanWrite = true
		perm.Reason = permOK
		return perm
	}
	perm.CanRead = probe != nil && len(probe()) > 0
	perm.CanWrite = false
	if perm.CanRead {
		perm.Reason = permReadOnly
	} else {
		perm.Reason = permDenied
	}
	return perm
}

// permissionSentinel 返回权限结论对应的哨兵错误（供上层判断 HTTP 状态码）；
// 权限充足时返回 nil。
func permissionSentinel(p *firewalldata.Permission) error {
	if p == nil || p.CanWrite {
		return nil
	}
	if !p.CanRead {
		return ErrPermission
	}
	return ErrReadOnly
}

// hasCapability 判断当前进程的有效能力位里是否含某能力。
//
// /proc/self/status 的 CapEff 是十六进制位图（如 0000003fffffffff）。
// 读不到（非 Linux / 受限环境）时按「无此结论」处理，由 uid 判定兜底 ——
// 宁可在有 caps 的环境里多提示一次，也不要静默放行。
func hasCapability(bit int) bool {
	data, err := os.ReadFile(`/proc/self/status`)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, `CapEff:`) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, `CapEff:`))
		return capBitSet(value, bit)
	}
	return false
}

// capBitSet 判断十六进制位图中第 bit 位是否为 1。
func capBitSet(hex string, bit int) bool {
	hex = strings.TrimSpace(strings.ToLower(hex))
	if hex == `` {
		return false
	}
	// 十六进制逐位展开到低位：定位 bit 所在的 nibble 与位偏移
	nibbleIndex := bit / 4
	offset := bit % 4
	if nibbleIndex >= len(hex) {
		return false
	}
	digit := hex[len(hex)-1-nibbleIndex]
	var value int
	switch {
	case digit >= '0' && digit <= '9':
		value = int(digit - '0')
	case digit >= 'a' && digit <= 'f':
		value = int(digit-'a') + 10
	default:
		return false
	}
	return value&(1<<offset) != 0
}

// ensureWritable 写操作前置检查：权限不足时返回错误，不下发任何命令。
// 返回哨兵错误（ErrPermission / ErrReadOnly）包装具体说明，
// 便于上层区分「完全没权限」与「只能读」，同时把「缺什么」带到页面。
func (s *FirewallService) ensureWritable(impl Manager) error {
	perm := s.detectPermission(func() []*firewalldata.Rule { return s.runtimeRules(impl) })
	sentinel := permissionSentinel(perm)
	if sentinel == nil {
		return nil
	}
	return fmt.Errorf(`%w: %s`, sentinel, perm.Reason)
}

// permissionForwards 端口转发场景的权限结论（只读探测走 iptables/nftables）。
func (s *FirewallService) permissionForwards() *firewalldata.Permission {
	return s.detectPermission(func() []*firewalldata.Rule {
		impl, err := s.backend(``)
		if err != nil {
			return nil
		}
		return s.runtimeRules(impl)
	})
}
