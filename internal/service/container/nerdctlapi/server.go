// Package nerdctlapi 为 nerdctl CLI 提供一层本地 Docker Engine API 适配桥。
//
// 标准 nerdctl 是 containerd 的 Docker 兼容 **CLI**，本身不监听 Docker API
// socket；而 GoPanel 的容器/镜像/网络/卷/网站管理全部按 Docker API 编写。
// 直接把 /run/containerd/containerd.sock 填进引擎设置会在第一个 /_ping 上失败。
//
// 本包在面板进程内监听一个本地 Unix socket（安全权限 0660），把 Docker API
// 请求翻译成 nerdctl 子命令；这样上层所有页面对“Docker 客户端”的调用都能
// 复用，无需为 nerdctl 重写一遍业务层。
//
// 覆盖范围以面板实际用到的 Docker API 子集为主；Docker 专属能力（daemon.json
// 读写、守护进程安全重启、构建缓存等）由上层按 KindNerdctl 做能力门禁。
package nerdctlapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// 适配桥固定 socket 路径（与 settingsdata.DefaultNerdctlEndpoint 保持一致）。
const socketPath = `/run/gopanel/nerdctl.sock`

var (
	startMu   sync.Mutex
	listener  net.Listener
	server    *http.Server
	started   bool
	startErr  error
	versionRe = regexp.MustCompile(`^/v[0-9]+\.[0-9]+(/|$)`)
)

// Available 判断当前 PATH 上是否有可执行的 nerdctl。
func Available() bool {
	_, err := exec.LookPath(`nerdctl`)
	return err == nil
}

// Endpoint 返回适配桥对外的 Docker API 端点。
func Endpoint() string { return settingsdata.DefaultNerdctlEndpoint }

// SocketPath 返回适配桥本地 socket 路径。
func SocketPath() string { return socketPath }

// Start 启动适配桥（幂等）。nerdctl 不存在时静默跳过（返回 nil）。
func Start() error {
	startMu.Lock()
	defer startMu.Unlock()
	if started {
		return startErr
	}
	started = true
	if !Available() {
		startErr = nil
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o750); err != nil {
		startErr = fmt.Errorf(`创建 nerdctl 适配桥目录失败: %w`, err)
		return startErr
	}
	// 上次异常退出留下的 socket 文件会阻止 Listen；先清理。
	_ = os.Remove(socketPath)
	lis, err := net.Listen(`unix`, socketPath)
	if err != nil {
		startErr = fmt.Errorf(`监听 nerdctl 适配桥失败: %w`, err)
		return startErr
	}
	// #nosec G302 -- Unix socket 需同组面板进程访问，0660 与 Docker socket 权限一致。
	if err := os.Chmod(socketPath, 0o660); err != nil {
		_ = lis.Close()
		startErr = fmt.Errorf(`设置 nerdctl 适配桥权限失败: %w`, err)
		return startErr
	}
	listener = lis
	server = &http.Server{Handler: http.HandlerFunc(handle), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(lis); err != nil && !errors.Is(err, http.ErrServerClosed) {
			startMu.Lock()
			startErr = err
			startMu.Unlock()
		}
	}()
	return nil
}

// Stop 关闭适配桥（测试与进程退出用）。
func Stop() {
	startMu.Lock()
	defer startMu.Unlock()
	if server != nil {
		_ = server.Close()
		server = nil
	}
	if listener != nil {
		_ = listener.Close()
		listener = nil
	}
	_ = os.Remove(socketPath)
	started = false
	startErr = nil
}

// --- Docker API 分发 ---

func handle(w http.ResponseWriter, r *http.Request) {
	path := versionRe.ReplaceAllString(r.URL.Path, `/`)
	switch {
	case path == `/_ping`:
		w.Header().Set(`API-Version`, `1.57`)
		w.Header().Set(`OSType`, `linux`)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `OK`)
	case path == `/version`:
		writeJSON(w, http.StatusOK, versionResponse())
	case path == `/info`:
		handleInfo(w, r)
	case path == `/containers/json`:
		handleContainerList(w, r)
	case path == `/containers/create`:
		handleContainerCreate(w, r)
	case strings.HasPrefix(path, `/containers/`):
		handleContainerSub(w, r, strings.TrimPrefix(path, `/containers/`))
	case strings.HasPrefix(path, `/exec/`):
		handleExecSub(w, r, strings.TrimPrefix(path, `/exec/`))
	case path == `/images/json`:
		handleImageList(w, r)
	case path == `/images/create`:
		handleImagePull(w, r)
	case path == `/images/load`:
		handleImageLoad(w, r)
	case path == `/images/prune`:
		handleImagePrune(w, r)
	case strings.HasPrefix(path, `/images/`):
		handleImageSub(w, r, strings.TrimPrefix(path, `/images/`))
	case strings.HasPrefix(path, `/distribution/`):
		writeDockerError(w, http.StatusNotImplemented, `nerdctl 适配桥暂不支持 distribution inspect`)
	case path == `/networks` || path == `/networks/`:
		handleNetworkList(w, r)
	case path == `/networks/create`:
		handleNetworkCreate(w, r)
	case strings.HasPrefix(path, `/networks/`):
		handleNetworkSub(w, r, strings.TrimPrefix(path, `/networks/`))
	case path == `/volumes` || path == `/volumes/`:
		handleVolumeList(w, r)
	case path == `/volumes/create`:
		handleVolumeCreate(w, r)
	case strings.HasPrefix(path, `/volumes/`):
		handleVolumeSub(w, r, strings.TrimPrefix(path, `/volumes/`))
	case path == `/system/df`:
		handleDiskUsage(w, r)
	case path == `/auth`:
		handleAuth(w, r)
	case path == `/build/prune`:
		handleBuildPrune(w, r)
	default:
		writeDockerError(w, http.StatusNotFound, `nerdctl 适配桥不支持该接口: `+r.Method+` `+path)
	}
}

func versionResponse() map[string]any {
	version := `unknown`
	if out, err := run(context.Background(), `version`, `--format`, `{{.Client.Version}}`); err == nil {
		version = strings.TrimSpace(string(out))
	}
	return map[string]any{
		`Version`:       version,
		`ApiVersion`:    `1.57`,
		`MinAPIVersion`: `1.24`,
		`GitCommit`:     `nerdctl`,
		`GoVersion`:     ``,
		`Os`:            `linux`,
		`Arch`:          `amd64`,
		`KernelVersion`: ``,
		`BuildTime`:     ``,
		`Components`: []map[string]string{
			{`Name`: `nerdctl`, `Version`: version},
		},
	}
}

func handleInfo(w http.ResponseWriter, _ *http.Request) {
	info := map[string]any{
		`ID`:                `nerdctl`,
		`Name`:              `nerdctl`,
		`ServerVersion`:     `nerdctl`,
		`OperatingSystem`:   `containerd`,
		`OSType`:            `linux`,
		`Architecture`:      `x86_64`,
		`Containers`:        0,
		`ContainersRunning`: 0,
		`ContainersPaused`:  0,
		`ContainersStopped`: 0,
		`Images`:            0,
		`Driver`:            `containerd`,
		`DockerRootDir`:     ``,
		`CgroupDriver`:      `systemd`,
		`NCPU`:              1,
		`MemTotal`:          0,
		`ServerErrors`:      []string{},
		`Warnings`:          []string{},
	}
	items, err := listSummary(true)
	if err == nil {
		info[`Containers`] = len(items)
		for _, item := range items {
			if item.State == `running` {
				info[`ContainersRunning`] = info[`ContainersRunning`].(int) + 1
			} else {
				info[`ContainersStopped`] = info[`ContainersStopped`].(int) + 1
			}
		}
	}
	if out, ierr := run(context.Background(), `images`, `-q`); ierr == nil {
		info[`Images`] = len(strings.Fields(string(out)))
	}
	writeJSON(w, http.StatusOK, info)
}

func handleDiskUsage(w http.ResponseWriter, r *http.Request) {
	// nerdctl 没有 Docker 的 /system/df 汇总接口；用 images / volumes / ps 拼出
	// 面板概览需要的计数与镜像累计大小。镜像层共享时 TotalSize 会偏高，但
	// 至少不再是全 0；逐镜像 SIZE 与 docker images 的口径一致。
	var layers int64
	var imageCount int64
	if out, err := run(r.Context(), `images`, `-q`); err == nil {
		ids := strings.Fields(string(out))
		imageCount = int64(len(ids))
		if len(ids) > 0 {
			if raw, err := run(r.Context(), append([]string{`image`, `inspect`}, ids...)...); err == nil {
				var list []struct {
					Size int64 `json:"Size"`
				}
				if json.Unmarshal(raw, &list) == nil {
					for _, item := range list {
						if item.Size > 0 {
							layers += item.Size
						}
					}
				}
			}
		}
	}
	var volumeCount int64
	if out, err := run(r.Context(), `volume`, `ls`, `-q`); err == nil {
		volumeCount = int64(len(strings.Fields(string(out))))
	}
	var containerCount int64
	if items, err := listSummary(true); err == nil {
		containerCount = int64(len(items))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		`LayersSize`: layers,
		`ImageUsage`: map[string]any{
			`TotalCount`: imageCount, `ActiveCount`: imageCount, `TotalSize`: layers,
			`Reclaimable`: 0,
		},
		`ContainerUsage`: map[string]any{
			`TotalCount`: containerCount, `ActiveCount`: 0, `TotalSize`: 0, `Reclaimable`: 0,
		},
		`VolumeUsage`: map[string]any{
			`TotalCount`: volumeCount, `ActiveCount`: 0, `TotalSize`: 0, `Reclaimable`: 0,
		},
		`BuildCacheUsage`: map[string]any{
			`TotalCount`: 0, `ActiveCount`: 0, `TotalSize`: 0, `Reclaimable`: 0,
		},
	})
}
