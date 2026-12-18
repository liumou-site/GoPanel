package runnerdeploy

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
)

func panelVersion() string {
	v := strings.TrimSpace(bootstrap.Version())
	if len(v) == 0 {
		return `gopanel`
	}
	return `gopanel-` + v
}

func hostProfile() (host string, cpuCores, memoryMB int) {
	host, _ = os.Hostname()
	if len(host) == 0 {
		host = `gopanel`
	}
	return host, runtime.NumCPU(), readMemoryTotalMB()
}

// readMemoryTotalMB 读取 /proc/meminfo 的 MemTotal，失败时返回 0。
func readMemoryTotalMB() int {
	data, err := os.ReadFile(`/proc/meminfo`)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, `MemTotal:`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.Atoi(fields[1])
		if err != nil {
			return 0
		}
		return kb / 1024
	}
	return 0
}

// ResetLink 清除已注册的节点令牌并按当前设置重连（重新使用一次性接入令牌注册）。
func (s *Service) ResetLink() {
	clearStateToken()
	s.Restart()
}
