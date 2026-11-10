// probe.go 体检的外部依赖抽象：读文件、查命令、statfs、读已挂载表。
//
// 抽出来是为了让判定逻辑能在任意环境（含非 Linux 的开发机）被单测覆盖：
// 真实宿主机上各机器状态千差万别，靠真实 /etc/fstab 断言不了任何东西。
package systemcheck

import (
	"bufio"
	"os"
	"strings"
	"syscall"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// mountEntry /proc/mounts 里的一条真实挂载。
type mountEntry struct {
	Device string // 设备名（/dev/vda1、/dev/mapper/vg-root、UUID=xxx 还原后）
	Path   string // 挂载点
	FSType string // 文件系统类型
	Source string // /proc/mounts 原始第 1 列（可能是 UUID=/LABEL= 形式）
}

// usage 一个文件系统的容量与 inode 用量（均由 statfs 得出）。
type usage struct {
	Total      uint64 // 总容量（字节）
	Used       uint64 // 已用（字节）
	Free       uint64 // 可用（字节，非特权用户可用）
	Inodes     uint64 // inode 总数
	InodesUsed uint64 // 已用 inode
	InodesFree uint64 // 可用 inode
}

// fsStat 单次 statfs 得到的原始块数字（未换算）。
type fsStat struct {
	BlockSize   uint64
	Blocks      uint64
	BlocksFree  uint64
	BlocksAvail uint64
	Files       uint64
	FilesFree   uint64
}

// probe 体检所需的环境能力。生产实现见 defaultProbe。
type probe struct {
	ReadFile func(path string) (string, error)        // 读文本文件
	ReadDir  func(path string) ([]string, error)      // 列出目录项名（不含路径）
	Statfs   func(path string) (*fsStat, error)       // statfs 系统调用
	Mounts   func() []mountEntry                      // 当前真实挂载点（/proc/mounts）
	Devices  func() map[string]string                 // 块设备 → 挂载点（用于反查 fstab 项是否已挂载）
	LookPath func(name string) bool                   // 可执行文件是否存在
	Run      func(name string, args ...string) string // 执行只读命令并取合并输出
	IsRoot   func() bool                              // 是否 root（决定能否读 shadow / systemctl 详情）
	IsLinux  func() bool                              // 是否 Linux 宿主

	pve *bool // PVE 环境判定结果（一次体检内只探测一次，见 pve.go）
}

// defaultProbe 生产实现：全部读取本机。
func defaultProbe() *probe {
	return &probe{
		ReadFile: func(path string) (string, error) {
			// #nosec G304 -- 读取对象固定为 /proc、/etc 下的只读探测路径，不含用户输入
			data, err := os.ReadFile(path)
			return string(data), err
		},
		ReadDir:  readDirNames,
		Statfs:   statfsPath,
		Mounts:   readMounts,
		Devices:  readBlockDevices,
		LookPath: func(name string) bool { return gcsexec.LookPath(name) != `` },
		Run:      runOutput,
		IsRoot:   func() bool { return os.Geteuid() == 0 },
		IsLinux:  func() bool { return isLinux() },
	}
}

// readDirNames 列目录项名（只读，用于核对 ESP 引导目录）。
func readDirNames(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

// statfsPath 调用 statfs 并把平台相关的字段宽度统一成 uint64。
//
// Bsize 在 64 位平台是 int64、32 位平台（arm/386）是 int32，
// 一律经有符号转无符号，避免三条交叉编译线各写一份。
func statfsPath(path string) (*fsStat, error) {
	var buf syscall.Statfs_t
	if err := syscall.Statfs(path, &buf); err != nil {
		return nil, err
	}
	return &fsStat{
		BlockSize:   toUint64(buf.Bsize),
		Blocks:      toUint64(buf.Blocks),
		BlocksFree:  toUint64(buf.Bfree),
		BlocksAvail: toUint64(buf.Bavail),
		Files:       toUint64(buf.Files),
		FilesFree:   toUint64(buf.Ffree),
	}, nil
}

// readMounts 解析 /proc/mounts，返回真实文件系统挂载点。
func readMounts() []mountEntry {
	f, err := os.Open(`/proc/mounts`)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	entries := make([]mountEntry, 0, 16)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		device := unescapeMount(fields[0])
		entries = append(entries, mountEntry{
			Device: device,
			Path:   unescapeMount(fields[1]),
			FSType: fields[2],
			Source: device,
		})
	}
	return entries
}

// readBlockDevices 读取 /proc/self/mountinfo，建立「设备 → 挂载点」索引。
//
// 比 /proc/mounts 多一层价值：mounts 里的设备名可能是 UUID=/LABEL= 形式，
// 而 mountinfo 的第 3 列是内核实际使用的设备号，第 10 列是源（source），
// 用它可以判断「fstab 里这条到底有没有真的挂上」。
func readBlockDevices() map[string]string {
	index := map[string]string{}
	f, err := os.Open(`/proc/self/mountinfo`)
	if err != nil {
		return index
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		// 格式：id parent major:minor root mountpoint opts [optional...] - fstype source superopts
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 {
			continue
		}
		source := ``
		for i, field := range fields {
			if field == `-` && i+2 < len(fields) {
				source = fields[i+2]
				break
			}
		}
		if source == `` {
			continue
		}
		index[source] = unescapeMount(fields[4])
	}
	return index
}

// runOutput 执行只读命令取输出（超时 5 秒，失败返回空串）。
func runOutput(name string, args ...string) string {
	res := gcsexec.Run(5, name, args...)
	if res.Err != nil {
		return ``
	}
	return strings.TrimSpace(res.Output)
}

// toUint64 把各平台宽度不一的块计数字段统一成 uint64。
func toUint64[T ~int32 | ~int64 | ~uint32 | ~uint64](v T) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v)
}

// unescapeMount 还原 /proc/mounts 中的八进制转义（\040 空格 / \011 制表 / \134 反斜杠）。
func unescapeMount(mount string) string {
	if !strings.Contains(mount, `\`) {
		return mount
	}
	var b strings.Builder
	for i := 0; i < len(mount); i++ {
		if mount[i] == '\\' && i+3 < len(mount) {
			if v, err := parseOctal(mount[i+1 : i+4]); err == nil {
				b.WriteByte(util.ToByte(util.ToUint64(v)))
				i += 3
				continue
			}
		}
		b.WriteByte(mount[i])
	}
	return b.String()
}

// now 便于测试替换时间来源。
var now = time.Now
