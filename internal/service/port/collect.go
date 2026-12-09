package port

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// netTable /proc/net 下的协议表文件与对应协议、地址族
type netTable struct {
	file     string   // /proc/net 下的相对文件路径（如 net/tcp）
	protocol Protocol // 对应网络协议（tcp / udp）
	family   string   // 地址族：ipv4 / ipv6
}

// netTables 参与采集的协议表（v4 / v6 的 tcp / udp）
var netTables = []netTable{
	{file: `net/tcp`, protocol: ProtocolTCP, family: `ipv4`},
	{file: `net/tcp6`, protocol: ProtocolTCP, family: `ipv6`},
	{file: `net/udp`, protocol: ProtocolUDP, family: `ipv4`},
	{file: `net/udp6`, protocol: ProtocolUDP, family: `ipv6`},
}

// tcpListenState TCP 监听态（01 = ESTABLISHED，0A = LISTEN）
const tcpListenState = `0A`

// inodeOwner socket inode 与进程的关联结果
type inodeOwner struct {
	PID     int    // 进程号
	Process string // 进程名
	Path    string // 进程可执行文件路径
	Cmdline string // 进程启动命令行
	User    string // 进程所属用户
}

// Collector 端口采集器
//
// 部署形态：二进制宿主机安装，直接读取本机 /proc。
type Collector struct{}

// NewCollector 创建采集器
func NewCollector() *Collector {
	return &Collector{}
}

// procDir 目标环境的 /proc 目录
func (c *Collector) procDir() string {
	return c.procPath(`proc`)
}

// procPath 拼接目标环境路径（本机路径）
func (c *Collector) procPath(parts ...string) string {
	segments := append([]string{`/`}, parts...)
	return filepath.Join(segments...)
}

// Collect 采集监听端口列表（按端口升序、协议排序）
func (c *Collector) Collect() []*ListeningPort {
	owners := c.inodeOwners()
	list := make([]*ListeningPort, 0, 64)
	for _, table := range netTables {
		list = append(list, c.parseTable(table, owners)...)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Port != list[j].Port {
			return list[i].Port < list[j].Port
		}
		return list[i].Protocol < list[j].Protocol
	})
	return list
}

// parseTable 解析单个 /proc/net 协议表
func (c *Collector) parseTable(table netTable, owners map[string]*inodeOwner) []*ListeningPort {
	f, err := os.Open(c.procPath(`proc`, table.file))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	out := make([]*ListeningPort, 0, 32)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	first := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if first { // 跳过表头
			first = false
			continue
		}
		if strings.Compare(line, ``) == 0 {
			continue
		}
		item := parseNetLine(line, table, owners)
		if item != nil {
			out = append(out, item)
		}
	}
	return out
}

// parseNetLine 解析一行 /proc/net 记录：
//
//	sl  local_address rem_address st tx_queue:rx_queue tr:tm->when retrnsmt uid timeout inode
//	0:  00000000:0016 00000000:0000 0A 00000000:00000000 ... 0 0 12345 1 ...
func parseNetLine(line string, table netTable, owners map[string]*inodeOwner) *ListeningPort {
	fields := strings.Fields(line)
	if len(fields) < 10 {
		return nil
	}
	// 监听判定：TCP 仅保留 LISTEN 态；UDP 无连接态，全部视为监听
	if strings.Compare(string(table.protocol), string(ProtocolTCP)) == 0 && !strings.EqualFold(fields[3], tcpListenState) {
		return nil
	}
	address, port, ok := parseLocalAddress(fields[1], table.family)
	if !ok {
		return nil
	}
	item := &ListeningPort{
		Port:     port,
		Protocol: string(table.protocol),
		Family:   table.family,
		Address:  address,
		Expose:   isExposeAddress(address),
	}
	// inode 为第 10 列（索引 9）
	if inode := strings.TrimSpace(fields[9]); strings.Compare(inode, ``) != 0 && strings.Compare(inode, `0`) != 0 {
		if owner, ok := owners[inode]; ok && owner != nil {
			item.PID = owner.PID
			item.Process = owner.Process
			item.Path = owner.Path
			item.Cmdline = owner.Cmdline
			item.User = owner.User
		}
	}
	if strings.Compare(item.Process, ``) == 0 {
		item.Process = `-`
	}
	return item
}

// parseLocalAddress 解析 /proc/net 的十六进制 local_address 字段
//
// IPv4：主机字节序十六进制，如 0100007F:1F90 => 127.0.0.1:8080
// IPv6：4 组 32 位小端十六进制，共 32 个字符
