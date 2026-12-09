// Package proxyserver 网站服务（nginx / openresty / caddy）的安装运行检测与默认服务管理。
//
// 默认服务解析规则：
//   - 面板自定义默认服务（设置中指定）且对应服务正在运行 → 采用自定义值；
//   - 无自定义时，仅一个服务安装并运行 → 自动设置为默认服务并持久化；
//   - 两个服务都安装并运行 → 不自动设置（返回空，需用户到设置中指定）；
//   - 都未安装/运行 → 返回空。
package proxyserver

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"

	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// 服务类型
const (
	ServerNginx     = `nginx`
	ServerOpenResty = `openresty`
	ServerCaddy     = `caddy`
)

// servers 受支持的服务列表（Detect / Resolve 的遍历顺序）
var servers = []string{ServerNginx, ServerOpenResty, ServerCaddy}

// binaryCandidates 各服务二进制探测候选：首项为按名探测（PATH），
// 其余为常见安装路径（OpenResty 默认装在 /usr/local/openresty，
// 主二进制名为 nginx，不在此列出则按名探测会漏检）。
var binaryCandidates = map[string][]string{
	ServerNginx: {`nginx`, `/usr/sbin/nginx`, `/usr/local/nginx/sbin/nginx`, `/usr/bin/nginx`},
	ServerOpenResty: {
		`openresty`,
		`/usr/local/openresty/nginx/sbin/nginx`,
		`/usr/local/openresty/nginx/sbin/openresty`,
		`/usr/local/openresty/bin/openresty`,
		`/usr/bin/openresty`,
		`/usr/local/bin/openresty`,
	},
	ServerCaddy: {`caddy`, `/usr/bin/caddy`, `/usr/local/bin/caddy`},
}

// processCandidates 各服务运行进程的探测命令（依次尝试，命中即认为运行中）。
// OpenResty 的 master/worker 进程名是 nginx，需按安装路径匹配完整命令行。
var processCandidates = map[string][][]string{
	ServerNginx:     {{`pgrep`, `-x`, `nginx`}},
	ServerOpenResty: {{`pgrep`, `-f`, `/usr/local/openresty`}, {`pgrep`, `-x`, `openresty`}},
	ServerCaddy:     {{`pgrep`, `-x`, `caddy`}},
}

// windowsProcessNames Windows 下 tasklist 的进程名（不含 .exe）
var windowsProcessNames = map[string]string{
	ServerNginx:     `nginx`,
	ServerOpenResty: `nginx`,
	ServerCaddy:     `caddy`,
}

const (
	defaultServerKVKey  = `system.proxy_server`
	defaultServerKVType = `system`
)

var (
	mu           sync.RWMutex
	cacheLoaded  bool
	cacheDefault string // 自定义默认服务（空 = 未设置，走自动检测）
)

// Detect 检测 nginx / openresty / caddy 的安装与运行状态。
//
// 两种安装形态都纳管：宿主机二进制/进程（原生）与 Docker 容器。
// 容器形态经 servicemgr 的容器口径判定（含已停止容器），
// 避免「容器里跑着 OpenResty、宿主机无任何痕迹」被误报为未安装。
func Detect() proxyserverdata.Status {
	containers := containerStatuses()
	out := proxyserverdata.Status{}
	for _, name := range servers {
		st := mergeContainerStatus(name, detectServer(name), containers)
		switch name {
		case ServerNginx:
			out.Nginx = st
		case ServerOpenResty:
			out.OpenResty = st
		case ServerCaddy:
			out.Caddy = st
		}
	}
	return out
}

// detectServer 检测单个服务的原生形态：二进制存在（安装）与进程运行中。
// 容器形态由 detect_container.go 的 mergeContainerStatus 合并。
func detectServer(name string) proxyserverdata.ServerStatus {
	return proxyserverdata.ServerStatus{
		Installed: binaryExists(name),
		Running:   processRunning(name),
	}
}

// binaryExists 查找服务二进制（按名探测 PATH，再探测常见安装目录）。
func binaryExists(name string) bool {
	for _, candidate := range binaryCandidates[name] {
		if strings.Contains(candidate, `/`) {
			if strings.Compare(gcsexec.LookPath(candidate), ``) != 0 {
				return true
			}
			continue
		}
		if strings.Compare(gcsexec.LookPath(candidate), ``) != 0 {
			return true
		}
		for _, dir := range []string{`/usr/sbin`, `/usr/local/bin`, `/usr/local/sbin`, `/opt/homebrew/bin`} {
			if strings.Compare(gcsexec.LookPath(dir+`/`+candidate), ``) != 0 {
				return true
			}
		}
	}
	return false
}

// processRunning 判断服务进程是否在运行。
// Linux/macOS 用 pgrep（经全局 gcs 执行器，按服务依次尝试候选命令）；
// Windows 用 tasklist（进程名带 .exe）。
// 注意：tasklist 的 /FI 过滤器参数含空格，gcs 按空格拆分参数无法原样传递，故保留 os/exec。
func processRunning(name string) bool {
	if strings.Compare(runtime.GOOS, `windows`) == 0 {
		process := windowsProcessNames[name]
		if strings.Compare(process, ``) == 0 {
			process = name
		}
		out, err := exec.Command(`tasklist`, `/FI`, `IMAGENAME eq `+process+`.exe`, `/NH`).Output()
		if err != nil {
			return false
		}
		return strings.Contains(string(out), process+`.exe`)
	}
	for _, args := range processCandidates[name] {
		res := gcsexec.Run(3, args[0], args[1:]...)
		if res.Err != nil {
			continue
		}
		for _, pid := range strings.Fields(res.Output) {
			// 容器内 nginx 进程在宿主机 /proc 中可见（共享内核），
			// 不能当成宿主机 systemd 服务在跑；否则会误报「运行中（宿主机）」。
			if !processInContainer(pid) {
				return true
			}
		}
	}
	return false
}

// processInContainer 判断进程是否属于容器（cgroup v1/v2 的常见标记）。
// 读不到 /proc 时按非容器处理，避免 macOS 等无 /proc 环境被误判。
func processInContainer(pid string) bool {
	if _, err := strconv.Atoi(pid); err != nil {
		return false
	}
	// #nosec G304 -- pid 已校验为纯数字，路径固定为 /proc/<pid>/cgroup。
	data, err := os.ReadFile(`/proc/` + pid + `/cgroup`)
	if err != nil {
		return false
	}
	return isContainerCgroup(string(data))
}

// isContainerCgroup cgroup 内容是否带容器运行时标记。
func isContainerCgroup(cgroup string) bool {
	cgroup = strings.ToLower(cgroup)
	for _, marker := range []string{`docker`, `kubepods`, `containerd`, `libpod`, `podman`, `lxc`, `kiri`} {
		if strings.Contains(cgroup, marker) {
			return true
		}
	}
	return false
}

// supportedServer 是否受支持的服务类型
func supportedServer(server string) bool {
	for _, name := range servers {
		if strings.Compare(name, server) == 0 {
			return true
		}
	}
	return false
}

// serverRunning 服务是否已安装且运行中
func serverRunning(status proxyserverdata.Status, server string) bool {
	var st proxyserverdata.ServerStatus
	switch server {
	case ServerNginx:
		st = status.Nginx
	case ServerOpenResty:
		st = status.OpenResty
	case ServerCaddy:
		st = status.Caddy
	default:
		return false
	}
	return st.Installed && st.Running
}

// Resolve 解析当前生效的默认服务与来源。
// 返回值：默认服务（nginx/openresty/caddy/空）、是否由自动检测刚设置（true 表示仅一个服务运行、已自动持久化）。
func Resolve() (string, bool) {
	custom := CustomDefault()
	status := Detect()

	if supportedServer(custom) {
		if serverRunning(status, custom) {
			return custom, false
		}
		return ``, false
	}

	running := make([]string, 0, len(servers))
	for _, name := range servers {
		if serverRunning(status, name) {
			running = append(running, name)
		}
	}
	if len(running) == 1 {
		_ = SetDefault(running[0])
		return running[0], true
	}
	return ``, false
}

// ResetCache 清空内存缓存（测试用）。
func ResetCache() {
	mu.Lock()
	cacheLoaded = false
	cacheDefault = ``
	mu.Unlock()
}
