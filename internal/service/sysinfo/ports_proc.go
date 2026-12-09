// ports_proc.go 监听端口采集的进程关联解析（/proc fd/inode 探测）。
package sysinfo

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func reverseBytes(data []byte) {
	for i, j := 0, len(data)-1; i < j; i, j = i+1, j-1 {
		data[i], data[j] = data[j], data[i]
	}
}

// processIDs 列出当前可见的所有进程号（按数值升序）
func processIDs(procDir string) []int {
	entries, err := osReadDir(procDir)
	if err != nil {
		return nil
	}
	pids := make([]int, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !isNumeric(entry.Name()) {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	return pids
}

// ownersOfInode 返回持有指定套接字 inode 的进程（带缓存避免重复扫描）
func ownersOfInode(pids []int, inode string, cache map[string][]PortProcess) []PortProcess {
	if strings.Compare(inode, ``) == 0 || strings.Compare(inode, `0`) == 0 {
		return []PortProcess{}
	}
	if owners, ok := cache[inode]; ok {
		return owners
	}
	owners := make([]PortProcess, 0, 1)
	procDir := procDirPath()
	for _, pid := range pids {
		if !pidOwnsInode(procDir, pid, inode) {
			continue
		}
		owners = append(owners, processInfo(procDir, pid))
	}
	cache[inode] = owners
	return owners
}

// pidOwnsInode 判断进程是否持有该套接字（扫描 /proc/<pid>/fd 的符号链接）
//
// 注意：进程在两次读取之间退出、fd 目录不可读（权限不足）等情况都按「不持有」处理，
// 因此扫描结果可能缺少个别进程，但不会影响端口列表本身的完整性。
func pidOwnsInode(procDir string, pid int, inode string) bool {
	fdDir := filepath.Join(procDir, strconv.Itoa(pid), `fd`)
	entries, err := osReadDir(fdDir)
	if err != nil {
		return false
	}
	suffix := `[` + inode + `]`
	for _, entry := range entries {
		link, err := os.Readlink(filepath.Join(fdDir, entry.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(link, `socket:`) && strings.HasSuffix(link, suffix) {
			return true
		}
	}
	return false
}

// processInfo 读取进程可执行文件路径与命令行
func processInfo(procDir string, pid int) PortProcess {
	base := filepath.Join(procDir, strconv.Itoa(pid))
	info := PortProcess{PID: pid, Name: processComm(base)}
	info.Path = processExe(base)
	if strings.Compare(info.Name, ``) == 0 {
		info.Name = filepath.Base(info.Path)
	}
	info.Command = processCommand(base)
	if strings.Compare(info.Command, ``) == 0 {
		info.Command = info.Path
	}
	return info
}

// processComm 进程名（/proc/<pid>/comm）
func processComm(base string) string {
	if name := trimLabel(readText(filepath.Join(base, `comm`))); strings.Compare(name, ``) != 0 {
		return name
	}
	return ``
}

// processExe 进程可执行文件路径（/proc/<pid>/exe，权限不足时退化为空并用 cmdline 兜底）
func processExe(base string) string {
	exe, err := os.Readlink(filepath.Join(base, `exe`))
	if err != nil {
		return ``
	}
	// 可执行文件被删除时内核会在路径后追加 " (deleted)"
	return strings.TrimSuffix(exe, ` (deleted)`)
}

// processCommand 进程命令行（/proc/<pid>/cmdline，参数以 NUL 分隔）
func processCommand(base string) string {
	// #nosec G304 -- 读取对象为 /proc/<pid> 探测路径，pid 由系统枚举得到
	raw, err := os.ReadFile(filepath.Join(base, `cmdline`))
	if err != nil {
		return ``
	}
	content := strings.TrimRight(string(raw), "\x00")
	if strings.Compare(content, ``) == 0 {
		return `` // 内核线程无命令行
	}
	return trimLabel(strings.ReplaceAll(content, "\x00", ` `))
}

// sortPorts 端口列表排序：先按端口号，再按协议、监听地址
func sortPorts(list []Port) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Port != list[j].Port {
			return list[i].Port < list[j].Port
		}
		if strings.Compare(list[i].Protocol, list[j].Protocol) != 0 {
			return list[i].Protocol < list[j].Protocol
		}
		return list[i].Address < list[j].Address
	})
}
