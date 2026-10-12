// permission.go 路由读写权限探测：先问「能不能做」，再决定「要不要做」。
//
// 路由的读写最终落在内核路由表上，改表需要 root（或 CAP_NET_ADMIN）；
// 权限不足时下发命令只会拿到一句命令报错，因此写操作前先做只读探测，
// 把「缺什么、怎么补」直接告诉用户。
//
// 判定顺序与防火墙模块同源（身份 + 只读实测）：
//  1. euid == 0 或持有 CAP_NET_ADMIN → 可读写；
//  2. 否则用只读命令实测：能列出路由表说明有读权限（只读）；读不到则无权限。
package route

import (
	"os"
	"strings"

	routedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/route"
)

// 权限检测结果文案（与防火墙模块保持一致的措辞，用户不必学两套说法）
const (
	permOK       = `权限充足，可读取并修改系统路由`
	permReadOnly = `当前进程只能读取路由，缺少修改路由所需的权限（需要 root 或 CAP_NET_ADMIN）`
	permDenied   = `无法读取系统路由，请以 root 运行面板`
)

// permissionHint 补齐权限的方式（随结论一并回传页面）
const permissionHint = `需要 root 或 CAP_NET_ADMIN 能力`

// CAP_NET_ADMIN 在 /proc/self/status 的 CapEff 位图中的位号
const capNetAdmin = 12

// unavailablePermission 环境缺 ip 命令时的权限结论（与权限无关，是环境缺失）。
func unavailablePermission() *routedata.Permission {
	return &routedata.Permission{
		CanRead:  false,
		CanWrite: false,
		Reason:   `当前环境未检测到 ip 命令（iproute2），无法读取或修改路由`,
		Hint:     `请在宿主机安装 iproute2（Debian/Ubuntu: apt install iproute2；RHEL 系: dnf install iproute）`,
	}
}

// Permission 返回当前进程的路由读写权限结论。
func (s *Service) Permission() *routedata.Permission {
	return resolvePermission(os.Geteuid(), hasCapNetAdmin(), s.probeReadable())
}

// probeReadable 只读实测：能否列出路由表（比只看 uid 可靠，能识别 caps 授予的场景）。
func (s *Service) probeReadable() bool {
	_, err := s.exec().Output(`ip`, `-4`, `-j`, `route`, `show`, `table`, `main`)
	return err == nil
}

// resolvePermission 纯函数内核，便于单测覆盖各组合。
func resolvePermission(euid int, capNet bool, readable bool) *routedata.Permission {
	perm := &routedata.Permission{
		Euid:    euid,
		IsRoot:  euid == 0,
		Hint:    permissionHint,
		CanRead: readable,
	}
	if perm.IsRoot || capNet {
		perm.CanRead = true
		perm.CanWrite = true
		perm.Reason = permOK
		return perm
	}
	perm.CanWrite = false
	if perm.CanRead {
		perm.Reason = permReadOnly
	} else {
		perm.Reason = permDenied
	}
	return perm
}

// hasCapNetAdmin 从 /proc/self/status 的 CapEff 位图判断是否持有 CAP_NET_ADMIN。
func hasCapNetAdmin() bool {
	data, err := os.ReadFile(`/proc/self/status`)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), `CapEff:`)
		if !ok {
			continue
		}
		return capBitSet(strings.TrimSpace(value), capNetAdmin)
	}
	return false
}

// capBitSet 十六进制能力位图中第 bit 位是否置位。
func capBitSet(hexMask string, bit int) bool {
	mask, err := parseHexUint(hexMask)
	if err != nil {
		return false
	}
	return mask&(uint64(1)<<uint(bit)) != 0
}
