package lxcapi

// lxcapi 是 GoPanel 内置的 Docker API → 标准 LXC CLI 适配桥。
//
// 标准 LXC（lxc-* 命令）不监听 Docker Engine API，因此面板无法像 Docker /
// Kiri / Podman / nerdctl 那样直接填写 socket。这里在 /run/gopanel/lxc.sock
// 起一个本地 HTTP 服务，把容器列表、详情、启停、日志、终端等请求翻译成
// lxc-ls / lxc-info / lxc-start / lxc-stop / lxc-attach 等命令。
//
// 能力边界（必须在 UI 上做门禁，不能假装支持）：
//   - 支持：已有 LXC 容器的列表 / 详情 / 启停 / 暂停 / 重命名 / 删除 /
//     日志 / stats / exec，网站管理可识别容器内的 NGINX。
//   - 不支持：Docker 镜像、网络、卷、compose、从镜像创建容器。LXC 是系统
//     容器，资源模型与 Docker 不同；这些接口返回 501，前端隐藏对应 Tab。
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

const (
	// SocketPath 适配桥监听的 Unix socket；与设置页的默认端点保持一致。
	SocketPath = `/run/gopanel/lxc.sock`
	// Endpoint 对外暴露的 Docker API 端点。
	Endpoint   = `unix://` + SocketPath
	apiVersion = `1.57`
)

var (
	startedMu sync.Mutex
	started   bool
	server    *http.Server
	versionRe = regexp.MustCompile(`^/v[0-9]+\.[0-9]+(/|$)`)
)

// Available 只在宿主机存在 LXC 核心命令时启用适配桥。
func Available() bool {
	for _, bin := range []string{`lxc-ls`, `lxc-info`, `lxc-start`, `lxc-stop`, `lxc-attach`, `lxc-destroy`} {
		if _, err := exec.LookPath(bin); err != nil {
			return false
		}
	}
	return true
}

// Start 启动适配桥。PATH 上没有 LXC 时静默跳过，不阻塞面板启动。
func Start() error {
	startedMu.Lock()
	defer startedMu.Unlock()
	if started {
		return nil
	}
	// 镜像目录初始化同步完成，磁盘扫描异步进行；即使宿主机没有 LXC，
	// 也不影响面板其他引擎。
	StartImageScan()
	if !Available() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(SocketPath), 0o750); err != nil {
		return fmt.Errorf(`创建 LXC 适配桥 socket 目录失败: %w`, err)
	}
	_ = os.Remove(SocketPath)
	ln, err := net.Listen(`unix`, SocketPath)
	if err != nil {
		return fmt.Errorf(`监听 LXC 适配桥 socket 失败: %w`, err)
	}
	// #nosec G302 -- Unix socket 需同组面板进程访问，0660 与 Docker socket 权限一致。
	if err := os.Chmod(SocketPath, 0o660); err != nil {
		_ = ln.Close()
		return fmt.Errorf(`设置 LXC 适配桥 socket 权限失败: %w`, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc(`/`, handle)
	server = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	started = true
	go func() {
		if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error(`LXC 适配桥退出`, zap.Error(err))
		}
	}()
	logger.Info(`LXC 适配桥已启动`, zap.String(`socket`, SocketPath))
	return nil
}

// Stop 关闭适配桥。
func Stop() {
	startedMu.Lock()
	defer startedMu.Unlock()
	if !started || server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
	_ = os.Remove(SocketPath)
	started = false
	server = nil
}

func handle(w http.ResponseWriter, r *http.Request) {
	path := versionRe.ReplaceAllString(r.URL.Path, `/`)
	w.Header().Set(`API-Version`, apiVersion)
	w.Header().Set(`Docker-Experimental`, `false`)
	w.Header().Set(`Ostype`, `linux`)

	switch {
	case strings.Compare(path, `/_ping`) == 0:
		w.Header().Set(`Content-Type`, `text/plain`)
		_, _ = w.Write([]byte(`OK`))
	case strings.Compare(path, `/version`) == 0:
		handleVersion(w)
	case strings.Compare(path, `/info`) == 0:
		handleInfo(w, r)
	case strings.Compare(path, `/system/df`) == 0:
		handleDiskUsage(w, r)
	case strings.Compare(path, `/auth`) == 0:
		writeDockerError(w, http.StatusNotImplemented, `LXC 适配桥不支持镜像仓库登录`)
	case strings.Compare(path, `/build/prune`) == 0:
		writeJSON(w, http.StatusOK, map[string]any{`CachesDeleted`: []string{}, `SpaceReclaimed`: 0})
	case strings.Compare(path, `/containers/json`) == 0:
		handleContainerList(w, r)
	case strings.Compare(path, `/containers/create`) == 0:
		// LXC 从模板创建属于宿主机运维动作，和 Docker 镜像创建语义不同；
		// 面板容器创建页在 LXC 引擎下隐藏，接口明确拒绝而不是误创系统容器。
		writeDockerError(w, http.StatusNotImplemented, `LXC 引擎不支持从 Docker 镜像创建容器，请先在宿主机用 lxc-create 创建`)
	case strings.HasPrefix(path, `/containers/`):
		handleContainerSub(w, r, strings.TrimPrefix(path, `/containers/`))
	case strings.HasPrefix(path, `/exec/`):
		handleExecSub(w, r, strings.TrimPrefix(path, `/exec/`))
	case strings.Compare(path, `/images/json`) == 0:
		writeJSON(w, http.StatusOK, []any{})
	case strings.Compare(path, `/networks`) == 0:
		writeJSON(w, http.StatusOK, []any{})
	case strings.Compare(path, `/volumes`) == 0:
		writeJSON(w, http.StatusOK, map[string]any{`Volumes`: []any{}, `Warnings`: []string{}})
	case strings.HasPrefix(path, `/images/`), strings.HasPrefix(path, `/networks/`), strings.HasPrefix(path, `/volumes/`):
		writeDockerError(w, http.StatusNotImplemented, `LXC 引擎不支持镜像 / 网络 / 卷接口`)
	default:
		writeDockerError(w, http.StatusNotFound, `LXC 适配桥没有该接口: `+r.Method+` `+path)
	}
}

func handleVersion(w http.ResponseWriter) {
	version := `unknown`
	if out, err := exec.Command(`lxc-ls`, `--version`).Output(); err == nil {
		version = strings.TrimSpace(string(out))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		`Version`:       version,
		`ApiVersion`:    apiVersion,
		`MinAPIVersion`: `1.24`,
		`GitCommit`:     `lxc`,
		`GoVersion`:     `go1.24`,
		`Os`:            `linux`,
		`Arch`:          `amd64`,
		`KernelVersion`: kernelVersion(),
		`Components`: []map[string]any{{
			`Name`: `Engine`, `Version`: version, `Details`: map[string]string{`ApiVersion`: apiVersion, `Arch`: `amd64`, `Os`: `linux`},
		}},
	})
}

func kernelVersion() string {
	if b, err := os.ReadFile(`/proc/sys/kernel/osrelease`); err == nil {
		return strings.TrimSpace(string(b))
	}
	return ``
}

func handleInfo(w http.ResponseWriter, _ *http.Request) {
	all, _ := listNames(true)
	running, _ := listNames(false)
	writeJSON(w, http.StatusOK, map[string]any{
		`ID`:                `gopanel-lxc`,
		`Containers`:        len(all),
		`ContainersRunning`: len(running),
		`ContainersPaused`:  countState(all, `paused`),
		`ContainersStopped`: len(all) - len(running) - countState(all, `paused`),
		`Images`:            0,
		`Driver`:            `lxc`,
		`DriverStatus`:      [][]string{{`LXC`, `native`}},
		`OperatingSystem`:   `LXC`,
		`Name`:              `lxc`,
		`ServerVersion`:     lxcVersion(),
		`Architecture`:      `x86_64`,
		`OSType`:            `linux`,
		`KernelVersion`:     kernelVersion(),
		`NCPU`:              0,
		`MemTotal`:          0,
		`DockerRootDir`:     lxcPath(),
		`HttpProxy`:         ``,
		`HttpsProxy`:        ``,
		`NoProxy`:           ``,
	})
}

func lxcVersion() string {
	if out, err := exec.Command(`lxc-ls`, `--version`).Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return `unknown`
}

func handleDiskUsage(w http.ResponseWriter, _ *http.Request) {
	all, _ := listNames(true)
	running, _ := listNames(false)
	writeJSON(w, http.StatusOK, map[string]any{
		`LayersSize`:      0,
		`ImageUsage`:      map[string]any{`TotalCount`: 0, `ActiveCount`: 0, `TotalSize`: 0, `Reclaimable`: 0},
		`ContainerUsage`:  map[string]any{`TotalCount`: len(all), `ActiveCount`: len(running), `TotalSize`: 0, `Reclaimable`: 0},
		`VolumeUsage`:     map[string]any{`TotalCount`: 0, `ActiveCount`: 0, `TotalSize`: 0, `Reclaimable`: 0},
		`BuildCacheUsage`: map[string]any{`TotalCount`: 0, `ActiveCount`: 0, `TotalSize`: 0, `Reclaimable`: 0},
	})
}

func countState(names []string, want string) int {
	n := 0
	for _, name := range names {
		status, _, _, _ := containerState(name)
		if strings.Compare(status, want) == 0 {
			n++
		}
	}
	return n
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeDockerError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{`message`: msg})
}
