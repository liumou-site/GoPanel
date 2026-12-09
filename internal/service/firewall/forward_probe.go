// forward_probe.go 源端口占用探测（新增转发的安全预检）。
//
// 为什么自己读 /proc 而不复用 service/port：那个包 import 本包
// （防火墙放行状态标注），反向依赖会成环。这里只需要「端口 + 协议 +
// 占用者」三样信息，做成不依赖外层的直读实现。
//
// 这一步是「源端口不能被搞挂」的第一道防线：socat 尝试监听一个已被占用
// 的端口只会启动失败（address already in use），但那时用户视角是
// 「配了转发却没反应」；事前把占用者报出来，失败原因才可行动。
package firewall

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 参与探测的 /proc/net 协议表。
var fwdNetTables = []struct {
	file     string
	protocol string
}{
	{`tcp`, `tcp`},
	{`tcp6`, `tcp`},
	{`udp`, `udp`},
	{`udp6`, `udp`},
}

// tcpListenState /proc/net 中 TCP 的 LISTEN 状态码。
const fwdTCPListenState = `0A`

// listenerEntry 一条本机监听记录（占用探测用）。
type listenerEntry struct {
	port     int
	protocol string
	inode    string
}

// scanListeners 读取本机监听中的 TCP / UDP 端口（UDP 无连接态，全部计入）。
func scanListeners() []listenerEntry {
	out := make([]listenerEntry, 0, 64)
	for _, table := range fwdNetTables {
		out = append(out, scanNetTable(filepath.Join(`/proc/net`, table.file), table.protocol)...)
	}
	return out
}

// scanNetTable 解析单个 /proc/net 协议表。
func scanNetTable(path, protocol string) []listenerEntry {
	// #nosec G304 -- 路径由调用方固定为 /proc/net/<表文件>，不接受外部输入
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	out := make([]listenerEntry, 0, 32)
	scanner := bufio.NewScanner(f)
	first := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if first { // 跳过表头
			first = false
			continue
		}
		if entry, ok := parseNetLine(line, protocol); ok {
			out = append(out, entry)
		}
	}
	return out
}

// parseNetLine 解析一行 /proc/net 记录：
//
//	sl  local_address rem_address st ... inode
//	0:  00000000:0016 00000000:0000 0A ... 12345
func parseNetLine(line, protocol string) (listenerEntry, bool) {
	fields := strings.Fields(line)
	if len(fields) < 10 {
		return listenerEntry{}, false
	}
	// TCP 只认 LISTEN 态；UDP 无连接态，全部视为在听
	if strings.Compare(protocol, `tcp`) == 0 && strings.Compare(fields[3], fwdTCPListenState) != 0 {
		return listenerEntry{}, false
	}
	colon := strings.LastIndex(fields[1], `:`)
	if colon < 0 {
		return listenerEntry{}, false
	}
	port, err := strconv.ParseInt(fields[1][colon+1:], 16, 32)
	if err != nil || port <= 0 {
		return listenerEntry{}, false
	}
	return listenerEntry{port: int(port), protocol: protocol, inode: strings.TrimSpace(fields[9])}, true
}

// srcPortOccupant 查询「协议 + 端口」上的监听者描述；未占用返回空串。
//
// 占用者描述形如 `sshd(pid 1234)`；进程名读不到时退化为 `pid 1234`，
// 再退化为 `未知进程`——至少让用户知道该找谁，而不是一句干巴巴的「占用」。
func srcPortOccupant(protocol, port string) string {
	num, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || num <= 0 {
		return ``
	}
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	for _, entry := range scanListeners() {
		if entry.port != num || strings.Compare(entry.protocol, protocol) != 0 {
			continue
		}
		return describeSocketOwner(entry.inode)
	}
	return ``
}

// unknownSocketOwner 反查不到占用进程时的描述（非 root 读不到他人 fd 也会落到这里）。
const unknownSocketOwner = `未知进程`

// describeSocketOwner 由 socket inode 反查占用进程。
func describeSocketOwner(inode string) string {
	if strings.Compare(strings.TrimSpace(inode), ``) == 0 || strings.Compare(inode, `0`) == 0 {
		return unknownSocketOwner
	}
	target := `socket:[` + inode + `]`
	procs, err := filepath.Glob(`/proc/[0-9]*`)
	if err != nil {
		return unknownSocketOwner
	}
	for _, proc := range procs {
		fds, err := filepath.Glob(filepath.Join(proc, `fd`, `*`))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(fd)
			if err != nil || strings.Compare(link, target) != 0 {
				continue
			}
			pid := filepath.Base(proc)
			return fmt.Sprintf(`%s(pid %s)`, procName(proc), pid)
		}
	}
	return unknownSocketOwner
}

// procName 读进程名（/proc/<pid>/comm），读不到回退空串。
func procName(proc string) string {
	// #nosec G304 -- proc 由 filepath.Glob(`/proc/[0-9]*`) 产生，路径形态固定
	data, err := os.ReadFile(filepath.Join(proc, `comm`))
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(data))
}
