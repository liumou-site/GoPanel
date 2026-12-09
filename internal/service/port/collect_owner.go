// collect_owner.go 监听端口的进程/属主解析（inode 关联、maps/status 探测）。
package port

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

func parseLocalAddress(raw, family string) (string, int, bool) {
	raw = strings.TrimSpace(raw)
	idx := strings.LastIndex(raw, `:`)
	if idx <= 0 {
		return ``, 0, false
	}
	addrHex, portHex := raw[:idx], raw[idx+1:]
	portVal, err := strconv.ParseInt(portHex, 16, 32)
	if err != nil || portVal <= 0 || portVal > 65535 {
		return ``, 0, false
	}
	var ip net.IP
	switch family {
	case `ipv6`:
		ip = parseIPv6Hex(addrHex)
	default:
		ip = parseIPv4Hex(addrHex)
	}
	if ip == nil {
		return ``, 0, false
	}
	return ip.String(), int(portVal), true
}

// parseIPv4Hex 解析 IPv4 十六进制（小端）
func parseIPv4Hex(addrHex string) net.IP {
	if len(addrHex) != 8 {
		return nil
	}
	value, err := strconv.ParseUint(addrHex, 16, 32)
	if err != nil {
		return nil
	}
	return net.IPv4(
		util.ToByte(value),
		util.ToByte(value>>8),
		util.ToByte(value>>16),
		util.ToByte(value>>24),
	)
}

// parseIPv6Hex 解析 IPv6 十六进制（4 组 32 位小端）
func parseIPv6Hex(addrHex string) net.IP {
	if len(addrHex) != 32 {
		return nil
	}
	bytes := make([]byte, 0, 16)
	for i := 0; i < 32; i += 8 {
		value, err := strconv.ParseUint(addrHex[i:i+8], 16, 32)
		if err != nil {
			return nil
		}
		bytes = append(bytes,
			util.ToByte(value), util.ToByte(value>>8), util.ToByte(value>>16), util.ToByte(value>>24))
	}
	return net.IP(bytes)
}

// isExposeAddress 判断监听地址是否对外暴露（任意地址）
func isExposeAddress(addr string) bool {
	switch addr {
	case `0.0.0.0`, `::`, `::0`:
		return true
	}
	return false
}

// inodeOwners 建立 socket inode -> 进程 的映射。
//
// 遍历 /proc/<pid>/fd，读取指向 socket:[<inode>] 的软链接，
// 从而把监听端口关联到具体进程。
func (c *Collector) inodeOwners() map[string]*inodeOwner {
	result := map[string]*inodeOwner{}
	entries, err := os.ReadDir(c.procDir())
	if err != nil {
		logger.Debug(`读取进程目录失败`, zap.String(`dir`, c.procDir()), zap.Error(err))
		return result
	}
	users := c.userNames()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fdDir := c.procPath(`proc`, entry.Name(), `fd`)
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue // 无权限（非 root）或进程已退出，跳过
		}
		owner := c.processInfo(entry.Name(), pid, users)
		for _, fd := range fds {
			inode := socketInode(c.procPath(`proc`, entry.Name(), `fd`, fd.Name()))
			if strings.Compare(inode, ``) == 0 {
				continue
			}
			if _, exists := result[inode]; !exists {
				result[inode] = owner
			}
		}
	}
	return result
}

// socketInode 解析 fd 软链接，返回 socket inode（非 socket 返回空）
func socketInode(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ``
	}
	if !strings.HasPrefix(target, `socket:[`) || !strings.HasSuffix(target, `]`) {
		return ``
	}
	return target[len(`socket:[`) : len(target)-1]
}

// processInfo 读取进程详情（名称 / 可执行文件路径 / 命令行 / 所属用户）
func (c *Collector) processInfo(pidName string, pid int, users map[string]string) *inodeOwner {
	owner := &inodeOwner{PID: pid}
	// 进程名：/proc/<pid>/comm
	if data, err := os.ReadFile(c.procPath(`proc`, pidName, `comm`)); err == nil {
		owner.Process = strings.TrimSpace(string(data))
	}
	// 可执行文件路径：优先 /proc/<pid>/exe（软链到真实文件）
	if target, err := os.Readlink(c.procPath(`proc`, pidName, `exe`)); err == nil {
		owner.Path = target
	}
	if strings.Compare(owner.Path, ``) == 0 {
		// 回退：/proc/<pid>/maps 的首个可执行映射（进程为僵死或权限不足时）
		owner.Path = firstExecFromMaps(c.procPath(`proc`, pidName, `maps`))
	}
	// 命令行：/proc/<pid>/cmdline（以 \0 分隔）
	if data, err := os.ReadFile(c.procPath(`proc`, pidName, `cmdline`)); err == nil {
		owner.Cmdline = strings.Join(strings.Fields(strings.ReplaceAll(string(data), "\x00", ` `)), ` `)
	}
	// 所属用户：/proc/<pid>/status 的 Uid 字段
	if data, err := os.ReadFile(c.procPath(`proc`, pidName, `status`)); err == nil {
		owner.User = userOfStatus(string(data), users)
	}
	if strings.Compare(owner.Process, ``) == 0 {
		owner.Process = filepath.Base(owner.Path)
	}
	if strings.Compare(owner.Path, ``) == 0 {
		owner.Path = `-`
	}
	return owner
}

// firstExecFromMaps 从 maps 文件中提取首个可执行文件路径
func firstExecFromMaps(path string) string {
	// #nosec G304 -- 路径为 /proc/<pid> 探测路径（pid 由系统枚举得到）
	f, err := os.Open(path)
	if err != nil {
		return ``
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		// 权限位含 x 表示可执行映射
		if !strings.Contains(fields[1], `x`) {
			continue
		}
		candidate := fields[len(fields)-1]
		if !strings.HasPrefix(candidate, `/`) {
			continue
		}
		return candidate
	}
	return ``
}

// userOfStatus 从 /proc/<pid>/status 提取 Uid 并转换为用户名
func userOfStatus(status string, users map[string]string) string {
	for _, line := range strings.Split(status, "\n") {
		if !strings.HasPrefix(line, `Uid:`) {
			continue
		}
		fields := strings.Fields(line[len(`Uid:`):])
		if len(fields) == 0 {
			return ``
		}
		if name, ok := users[fields[0]]; ok {
			return name
		}
		return fields[0]
	}
	return ``
}

// userNames 读取 /etc/passwd 建立 uid -> 用户名 映射
func (c *Collector) userNames() map[string]string {
	result := map[string]string{}
	f, err := os.Open(c.procPath(`etc`, `passwd`))
	if err != nil {
		return result
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Split(line, `:`)
		if len(fields) < 3 {
			continue
		}
		result[fields[2]] = fields[0]
	}
	return result
}

// FormatPort 端口展示格式（协议/端口，便于日志与筛选）
func FormatPort(protocol string, port int) string {
	return fmt.Sprintf(`%d/%s`, port, protocol)
}
