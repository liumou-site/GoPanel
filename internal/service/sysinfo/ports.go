package sysinfo

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 端口采集实现说明：
//
//   - 列表来源：/proc/net/tcp、/proc/net/tcp6、/proc/net/udp、/proc/net/udp6
//     （分别对应 tcp / tcp6 / udp / udp6 协议），仅保留状态为 LISTEN
//     （TCP）或 UNCONN（UDP）的监听项，即真正对外提供服务的端口；
//   - 关联进程：遍历 /proc/<pid>/fd 找出持有该监听套接字 inode 的进程，
//     再从 /proc/<pid>/exe 与 /proc/<pid>/cmdline 得到进程路径与命令行；
//   - 部署形态：二进制宿主机安装，采集根目录固定为 /proc；
//   - 纯标准库实现，不依赖 lsof / ss / netstat 等外部命令。

// procDirEnvForTest 仅测试使用：直接指定采集进程信息的 /proc 目录，
// 便于在临时目录中构造 /proc 结构验证采集逻辑
const procDirEnvForTest = `GOPANEL_PROC_DIR_FOR_TEST`

// networkFiles 需要解析的 /proc/net 文件与对应协议
var networkFiles = []struct {
	file     string // /proc/net 下的文件名
	protocol string // 对应协议标识
}{
	{`tcp`, ProtocolTCP},
	{`tcp6`, ProtocolTCP6},
	{`udp`, ProtocolUDP},
	{`udp6`, ProtocolUDP6},
}

// listStates 各协议下代表「正在监听」的连接状态
var listStates = map[string]string{
	ProtocolTCP:  `0A`, // TCP_LISTEN
	ProtocolTCP6: `0A`,
	ProtocolUDP:  `07`, // UDP 未连接（无对端）
	ProtocolUDP6: `07`,
}

// collectPorts 采集主机监听端口
func collectPorts() *PortOverview {
	procDir := procDirPath()
	pids := processIDs(procDir)
	// inode -> 进程信息（同一端口可能被多个进程复用，如 SO_REUSEPORT）
	inodeOwners := make(map[string][]PortProcess)
	portList := make([]Port, 0, 16)
	for _, item := range networkFiles {
		for _, entry := range listenEntries(procDir, item.file) {
			processes := ownersOfInode(pids, entry.inode, inodeOwners)
			portList = append(portList, Port{
				Protocol:  item.protocol,
				Address:   entry.address,
				Port:      entry.port,
				Family:    entry.family,
				Processes: processes,
			})
		}
	}
	sortPorts(portList)
	return &PortOverview{List: portList, Total: len(portList)}
}

// procDirPath 返回采集所用的 /proc 目录：
// 二进制宿主机安装下固定为本机 /proc（测试时经 procDirEnvForTest 指定临时目录）。
func procDirPath() string {
	if dir := strings.TrimSpace(os.Getenv(procDirEnvForTest)); strings.Compare(dir, ``) != 0 {
		return dir
	}
	return `/proc`
}

// listenEntry /proc/net 中的一条监听记录
type listenEntry struct {
	protocol string // 协议：tcp / tcp6 / udp / udp6
	address  string // 监听地址（可读形式）
	port     int    // 端口号
	family   string // 地址族：ipv4 / ipv6
	inode    string // socket inode（用于关联进程）
}

// listenEntries 解析 /proc/net 下单个文件中的监听项
func listenEntries(procDir, name string) []listenEntry {
	path := filepath.Join(procDir, `net`, name)
	family := FamilyIPv4
	if strings.HasSuffix(name, `6`) {
		family = FamilyIPv6
	}
	entries := make([]listenEntry, 0, 16)
	for index, line := range readLines(path) {
		if index == 0 { // 首行为表头
			continue
		}
		fields := splitFields(line)
		if len(fields) < 10 {
			continue
		}
		if !equalFold(fields[3], listStates[protocolOfFile(name)]) {
			continue
		}
		address, port, ok := parseNetAddress(fields[1])
		if !ok {
			continue
		}
		entries = append(entries, listenEntry{
			protocol: protocolOfFile(name),
			address:  address,
			port:     port,
			family:   family,
			inode:    fields[9],
		})
	}
	return entries
}

// protocolOfFile 由 /proc/net 文件名得到协议标识
func protocolOfFile(name string) string {
	switch name {
	case `tcp`:
		return ProtocolTCP
	case `tcp6`:
		return ProtocolTCP6
	case `udp`:
		return ProtocolUDP
	default:
		return ProtocolUDP6
	}
}

// parseNetAddress 解析 local_address 字段（形如 0100007F:1F90）
func parseNetAddress(raw string) (address string, port int, ok bool) {
	hexAddr, hexPort, found := cut(raw, `:`)
	if !found {
		return ``, 0, false
	}
	value, err := strconv.ParseUint(hexPort, 16, 32)
	if err != nil {
		return ``, 0, false
	}
	return formatNetAddress(hexAddr), int(value), true
}

// formatNetAddress 把 /proc/net 中的十六进制地址还原为可读地址。
//
// 地址字段长度即地址族：8 字符 = IPv4（4 字节），32 字符 = IPv6（16 字节）；
// 每 32 位字按主机字节序存储，故需按 4 字节为一组反转。
func formatNetAddress(hexAddr string) string {
	hexAddr = strings.ToUpper(strings.TrimSpace(hexAddr))
	if len(hexAddr) != 8 && len(hexAddr) != 32 {
		return hexAddr
	}
	raw := make([]byte, 0, len(hexAddr)/2)
	for i := 0; i < len(hexAddr); i += 2 {
		value, err := strconv.ParseUint(hexAddr[i:i+2], 16, 8)
		if err != nil {
			return hexAddr
		}
		raw = append(raw, byte(value))
	}
	for i := 0; i < len(raw); i += 4 {
		reverseBytes(raw[i : i+4])
	}
	return net.IP(raw).String()
}

// reverseBytes 原地反转字节切片
