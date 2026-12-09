// engine_user_sockets.go 用户级容器引擎端点扫描（普通用户跑 Podman / Kiri 的场景）。
// 系统级引擎（Docker / Kiri 服务 / Podman 服务）的 socket 是固定的；普通用户
// 自己启动的 rootless Podman（/run/user/<uid>/podman/podman.sock）与用户态
// Kiri（~/.kiri/run/docker.sock）不在默认目录里。面板以 root 身份运行时能
// 直接连这些 socket，因此把它们扫描出来作为可选引擎，才能纳管其他用户的容器。
//
// 扫描只做 stat 级检查；连通性由 Probe 负责，可连性由 endpointAccessible 判断。
package container

import (
	"net"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

const (
	// userSocketDialTimeout 用户级 socket 可连性探测超时（本机 unix socket，毫秒级）。
	userSocketDialTimeout = 150 * time.Millisecond
	// accessibleCacheTTL 可连性结果缓存时间：避免每个容器请求都重连一遍。
	accessibleCacheTTL = 15 * time.Second
)

// userEngineRoots 扫描根目录（单测可替换为临时目录）。
var userEngineRoots = struct {
	runUser string
	home    string
}{runUser: `/run/user`, home: `/home`}

// accessibleCacheFn 可连性探测函数（单测可替换）。
var accessibleCacheFn = probeEndpointAccessible

// accessibleCache 端点可连性缓存（key=规范化端点）。
var (
	accessibleMu    sync.Mutex
	accessibleCache = map[string]accessibleEntry{}
)

type accessibleEntry struct {
	ok bool
	at time.Time
}

// userCandidatesCache 扫描结果短缓存：ResolveEndpoint 每次容器请求都会走一遍
// 引擎可用性判定，目录扫描没必要重复执行。
var (
	userCandidatesMu    sync.Mutex
	userCandidatesAt    time.Time
	userCandidatesItems []settingsdata.EngineCandidate
)

const userCandidatesCacheTTL = 5 * time.Second

// UserEngineCandidates 扫描普通用户自己的引擎 socket（rootless Podman / 用户态 Kiri）。
//
// 只返回真实存在的 socket，按端点路径排序保证列表稳定；同一端点只出现一次。
func UserEngineCandidates() []settingsdata.EngineCandidate {
	userCandidatesMu.Lock()
	defer userCandidatesMu.Unlock()
	if time.Since(userCandidatesAt) < userCandidatesCacheTTL {
		out := make([]settingsdata.EngineCandidate, len(userCandidatesItems))
		copy(out, userCandidatesItems)
		return out
	}
	items := scanUserEngineCandidates()
	userCandidatesAt, userCandidatesItems = time.Now(), items
	out := make([]settingsdata.EngineCandidate, len(items))
	copy(out, items)
	return out
}

// scanUserEngineCandidates 实际执行目录扫描（结果由 UserEngineCandidates 缓存）。
func scanUserEngineCandidates() []settingsdata.EngineCandidate {
	seen := make(map[string]bool)
	out := make([]settingsdata.EngineCandidate, 0, 8)
	add := func(path, kind, owner string) {
		endpoint := `unix://` + path
		if seen[endpoint] || !isUnixSocket(path) {
			return
		}
		seen[endpoint] = true
		owner = strings.TrimSpace(owner)
		if strings.Compare(owner, ``) == 0 {
			owner = `root`
		}
		out = append(out, settingsdata.EngineCandidate{
			Kind:             kind,
			Label:            CandidateLabel(kind, owner),
			Endpoint:         endpoint,
			Owner:            owner,
			Exists:           true,
			RestrictedReason: userEngineRestriction(kind, path),
		})
	}

	// /run/user/<uid>/podman/podman.sock：rootless Podman（最常见）。
	// /run/user/<uid>/kiri/docker.sock：按 XDG_RUNTIME_DIR 启动的用户态 Kiri。
	if entries, err := os.ReadDir(userEngineRoots.runUser); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || !isNumeric(entry.Name()) {
				continue
			}
			uid := strings.TrimSpace(entry.Name())
			if strings.Compare(uid, `0`) == 0 {
				continue // root 的默认端点已由引擎目录覆盖
			}
			base := filepath.Join(userEngineRoots.runUser, uid)
			owner := usernameOfUID(uid)
			add(filepath.Join(base, `podman`, `podman.sock`), settingsdata.KindPodman, owner)
			add(filepath.Join(base, `kiri`, `docker.sock`), settingsdata.KindKiri, owner)
		}
	}

	// /home/<user>/.kiri/run/docker.sock：用户直接执行 `kiri daemon` 的默认位置。
	if entries, err := os.ReadDir(userEngineRoots.home); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || strings.Compare(entry.Name(), ``) == 0 {
				continue
			}
			add(filepath.Join(userEngineRoots.home, entry.Name(), `.kiri`, `run`, `docker.sock`),
				settingsdata.KindKiri, entry.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Endpoint < out[j].Endpoint })
	return out
}

// CandidateLabel 引擎展示名：系统级引擎用类型名，用户级端点带所属用户。
func CandidateLabel(kind, owner string) string {
	base := KindLabel(kind)
	if strings.Compare(strings.TrimSpace(owner), ``) == 0 || strings.Compare(owner, `root`) == 0 {
		return base
	}
	return base + `（` + owner + `）`
}

// OwnerOfEndpoint 解析端点所属的宿主用户：unix socket 按目录约定解析，
// tcp 端点无法离线判定，返回空串。
func OwnerOfEndpoint(endpoint string) string {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || !strings.EqualFold(parsed.Scheme, `unix`) {
		return ``
	}
	return ownerOfSocketPath(parsed.Path)
}

// ownerOfSocketPath 按 socket 路径解析用户：/run/user/<uid>/... 查 uid，
// /home/<user>/... 取用户名，其余（/run/*.sock 系统服务）视为 root。
func ownerOfSocketPath(path string) string {
	clean := filepath.Clean(path)
	if strings.HasPrefix(clean, `/run/user/`) {
		rest := strings.TrimPrefix(clean, `/run/user/`)
		uid := strings.SplitN(rest, `/`, 2)[0]
		if strings.Compare(uid, ``) != 0 {
			return usernameOfUID(uid)
		}
	}
	if strings.HasPrefix(clean, `/home/`) {
		rest := strings.TrimPrefix(clean, `/home/`)
		name := strings.SplitN(rest, `/`, 2)[0]
		if strings.Compare(name, ``) != 0 {
			return name
		}
	}
	if strings.Compare(clean, `/root`) == 0 || strings.HasPrefix(clean, `/root/`) {
		return `root`
	}
	return `root`
}

// usernameOfUID 将 uid 转成用户名；查不到时退回 uid 字符串。
func usernameOfUID(uid string) string {
	if u, err := user.LookupId(uid); err == nil && strings.Compare(strings.TrimSpace(u.Username), ``) != 0 {
		return u.Username
	}
	return uid
}

// isUnixSocket 判断路径是否是真实存在的 unix socket 文件。
func isUnixSocket(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeSocket != 0
}

// isNumeric 判断目录名是否全为数字（/run/user 下按 uid 命名）。
func isNumeric(text string) bool {
	if strings.Compare(text, ``) == 0 {
		return false
	}
	_, err := strconv.ParseUint(text, 10, 64)
	return err == nil
}

// endpointAccessible 判断当前面板用户能否连上端点。
//
// root 身份可直接连任意已存在的 socket，不做额外试连（生产常态，零开销）；
// 普通用户身份才按 socket 权限试连，结果缓存 15 秒，避免每个请求都重连。
func endpointAccessible(endpoint string) bool {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return false
	}
	if !strings.EqualFold(parsed.Scheme, `unix`) {
		return true // tcp 端点的可达性交给 Probe
	}
	// root 身份不受 socket 权限限制：存在即可用（生产常态，零额外开销）。
	if os.Geteuid() == 0 {
		return endpointExistsFn(endpoint)
	}
	clean := strings.TrimSpace(endpoint)
	accessibleMu.Lock()
	entry, ok := accessibleCache[clean]
	accessibleMu.Unlock()
	if ok && time.Since(entry.at) < accessibleCacheTTL {
		return entry.ok
	}
	ok = accessibleCacheFn(clean, parsed.Path)
	accessibleMu.Lock()
	accessibleCache[clean] = accessibleEntry{ok: ok, at: time.Now()}
	accessibleMu.Unlock()
	return ok
}

// probeEndpointAccessible 实际试连 unix socket（只建连，不发请求）。
func probeEndpointAccessible(_ string, path string) bool {
	conn, err := net.DialTimeout(`unix`, path, userSocketDialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// SetEndpointAccessibleForTest 仅供单测替换可连性探测并清空缓存（返回还原函数）。
func SetEndpointAccessibleForTest(fn func(endpoint string) bool) func() {
	oldFn := accessibleCacheFn
	oldCache := accessibleCache
	accessibleCacheFn = func(endpoint, _ string) bool { return fn(endpoint) }
	accessibleMu.Lock()
	accessibleCache = map[string]accessibleEntry{}
	accessibleMu.Unlock()
	return func() {
		accessibleCacheFn = oldFn
		accessibleMu.Lock()
		accessibleCache = oldCache
		accessibleMu.Unlock()
	}
}

// SetUserEngineRootsForTest 仅供单测替换扫描根目录（返回还原函数）。
func SetUserEngineRootsForTest(runUser, home string) func() {
	old := userEngineRoots
	userEngineRoots.runUser, userEngineRoots.home = runUser, home
	userCandidatesMu.Lock()
	userCandidatesAt, userCandidatesItems = time.Time{}, nil
	userCandidatesMu.Unlock()
	return func() {
		userEngineRoots = old
		userCandidatesMu.Lock()
		userCandidatesAt, userCandidatesItems = time.Time{}, nil
		userCandidatesMu.Unlock()
	}
}

// ResetEndpointAccessibilityCache 清空可连性缓存（引擎切换 / 用户登录变化后调用）。
func ResetEndpointAccessibilityCache() {
	accessibleMu.Lock()
	accessibleCache = map[string]accessibleEntry{}
	accessibleMu.Unlock()
}

// userEngineRestriction 用户级端点的可用性限制。
//
// Linux 上 Kiri 是系统级 root 守护进程：普通用户执行 `kiri daemon` 虽能拉起
// 一个 socket，但创建容器会直接报 "needs root"。这种端点可以连、能列出已有
// 数据，却不能作为容器引擎使用；把它标成「受限」而不是「已安装」，避免用户
// 选中后每一个创建 / 启动操作都失败。Kiri 的正确多用户方式是
// `sudo kiri host-access <用户>` 加入 kiri 组，共用 /run/kiri/docker.sock。
func userEngineRestriction(kind, path string) string {
	if strings.Compare(runtime.GOOS, `linux`) != 0 || !strings.EqualFold(kind, settingsdata.KindKiri) {
		return ``
	}
	if strings.Contains(filepath.ToSlash(path), `/.kiri/`) ||
		strings.HasPrefix(filepath.ToSlash(path), `/run/user/`) {
		return `Linux 上 Kiri 需要 root 守护进程；请执行 sudo kiri host-access <用户> 加入 kiri 组，改用系统级 Kiri`
	}
	return ``
}
