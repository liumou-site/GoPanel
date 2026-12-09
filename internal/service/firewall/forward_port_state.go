// forward_port_state.go 转发规则的源端口状态检测。
//
// 复用了新增规则时的占用探测（forward_probe.go 的 /proc/net 直读），但把
// 「一次扫描、多条规则共用」做成快照：几十条规则逐条扫 /proc 再反查 fd 太贵，
// 而这类检测在后台按固定周期反复执行，必须把成本压到每个周期一次。
package firewall

import (
	"strconv"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// portBindings 一次扫描得到的本机监听快照（键为 "tcp:8080"）。
type portBindings struct {
	binds  map[string]listenerEntry // 协议 + 端口 → 监听记录
	owners map[string]string        // socket inode → 占用者描述（命中过的才缓存）
}

// newPortBindings 由监听记录构造快照；owners 可预置（测试用，避免反查 /proc）。
func newPortBindings(entries []listenerEntry, owners map[string]string) *portBindings {
	b := &portBindings{
		binds:  make(map[string]listenerEntry, len(entries)),
		owners: make(map[string]string, len(owners)),
	}
	for inode, desc := range owners {
		b.owners[inode] = desc
	}
	for _, entry := range entries {
		b.binds[bindingKey(entry.protocol, entry.port)] = entry
	}
	return b
}

// scanPortBindings 扫描本机当前监听中的端口（/proc/net 直读）。
func scanPortBindings() *portBindings {
	return newPortBindings(scanListeners(), nil)
}

// bindingKey 快照键（协议统一小写）。
func bindingKey(protocol string, port int) string {
	return strings.ToLower(strings.TrimSpace(protocol)) + `:` + strconv.Itoa(port)
}

// occupant 查询「协议 + 端口」上的监听者；返回占用者描述与是否被监听。
func (b *portBindings) occupant(protocol, port string) (string, bool) {
	num, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || num <= 0 {
		return ``, false
	}
	entry, ok := b.binds[bindingKey(protocol, num)]
	if !ok {
		return ``, false
	}
	return b.owner(entry.inode), true
}

// owner 由 socket inode 反查进程（同一 inode 只反查一次）。
func (b *portBindings) owner(inode string) string {
	if desc, ok := b.owners[inode]; ok {
		return desc
	}
	desc := describeSocketOwner(inode)
	b.owners[inode] = desc
	return desc
}

// isSocatOwner 占用者是否为本面板拉起的 socat（进程名以 socat 开头）。
func isSocatOwner(occupant string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(occupant)), `socat`)
}

// classifySrcPort 源端口状态判定（纯函数，便于单测）。
//
//   - 规则在跑且端口由 socat 监听 → listening（正常）；
//   - 规则在跑、端口被别人占着 → conflict（被抢占，socat 实际已失效）；
//   - 规则在跑、端口没人听 → unbound（进程活着却没绑定端口，属异常）；
//   - 规则没跑、端口被别人占着 → conflict（换端口或停掉占用者才能启用）；
//   - 规则没跑、端口空闲 → idle（正常：停用状态）。
//
// 占用者读不出来时（非 root 读不到别人的 /proc/<pid>/fd）：规则在跑就按本规则
// 监听处理——无法确认不等于冲突，不能把权限不足误报成端口被抢。
func classifySrcPort(running bool, occupant string, occupied bool) string {
	switch {
	case running && occupied && isSocatOwner(occupant):
		return firewalldata.SrcPortListening
	case running && occupied && strings.Compare(occupant, unknownSocketOwner) == 0:
		return firewalldata.SrcPortListening
	case running && occupied:
		return firewalldata.SrcPortConflict
	case running:
		return firewalldata.SrcPortUnbound
	case occupied:
		return firewalldata.SrcPortConflict
	default:
		return firewalldata.SrcPortIdle
	}
}
