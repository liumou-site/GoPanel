// fake_engine_test.go 伪 Docker Engine 测试辅助。
//
// 在 unix socket 上起一个按路由表应答的 HTTP 服务，模拟 Docker Engine API，
// 供列表 / 生命周期 / 日志 / 导出 / 探针等服务层单测使用：
//   - 自动 t.Setenv("DOCKER_HOST", ...)，经 ResolveEndpoint 把引擎调用引入伪引擎；
//   - 自动应答 /_ping（API-Version 头），配合 moby 客户端 API 版本协商，
//     后续请求自带 /vX.Y 前缀，路由匹配前自动剥离；
//   - 记录请求 method / path / query，供参数透传断言。
package container

import (
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"go.uber.org/goleak"
)

// fakeAPIVersion 伪引擎上报的 API 版本（≥1.52 使 DiskUsage 走新版响应格式）。
const fakeAPIVersion = `1.57`

// versionPrefix /vX.Y 版本前缀（moby 客户端协商后请求路径自带），替换为 $1 剥离。
var versionPrefix = regexp.MustCompile(`^/v[0-9]+\.[0-9]+(/|$)`)

// fakeRequest 伪引擎收到的一条请求记录。
type fakeRequest struct {
	Method   string
	Path     string // 已剥离 /vX.Y 版本前缀
	RawQuery string
}

// fakeEngine 伪 Docker Engine（unix socket + 路由表）。
type fakeEngine struct {
	t    *testing.T
	srv  *http.Server
	sock string

	mu       sync.Mutex
	routes   map[string]http.HandlerFunc
	requests []fakeRequest
}

// newFakeEngine 创建伪引擎并在 t.TempDir() 下监听 unix socket，
// 自动注入 DOCKER_HOST；t.Cleanup 关闭服务（配合 goleak，不留后台协程）。
func newFakeEngine(t *testing.T) *fakeEngine {
	t.Helper()
	return startFakeEngine(t, true)
}

// newFakeEngineNoLeakCheck 与 newFakeEngine 相同，但不注册 goleak 断言：
// 一个测试需要多个伪引擎时，goleak 只由第一个注册（否则先注册的断言会在
// 另一个引擎的 Serve 协程还没退出时执行）。
func newFakeEngineNoLeakCheck(t *testing.T) *fakeEngine {
	t.Helper()
	return startFakeEngine(t, false)
}

// startFakeEngine 伪引擎创建实现；leakCheck 控制是否注册 goleak 断言。
func startFakeEngine(t *testing.T, leakCheck bool) *fakeEngine {
	t.Helper()
	f := &fakeEngine{
		t:      t,
		routes: map[string]http.HandlerFunc{},
	}
	f.srv = &http.Server{Handler: http.HandlerFunc(f.serve)}
	// 默认 /_ping：moby 客户端 API 版本协商首个请求（HEAD，回退 GET）。
	f.handle(`HEAD`, `/_ping`, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(`API-Version`, fakeAPIVersion)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`OK`))
	})
	f.handle(`GET`, `/_ping`, f.routes[`HEAD /_ping`])

	sock := t.TempDir() + `/docker.sock`
	lis, err := net.Listen(`unix`, sock)
	if err != nil {
		t.Fatalf("监听 unix socket 失败: %v", err)
	}
	served := make(chan struct{})
	go func() {
		_ = f.srv.Serve(lis)
		close(served)
	}()
	// 清理顺序为 LIFO：先关闭服务并等 Serve 退出（停掉 Serve 与空闲连接协程），
	// 再用 goleak 断言本测试没有留下 goroutine。
	if leakCheck {
		t.Cleanup(func() { goleak.VerifyNone(t) })
	}
	t.Cleanup(func() {
		_ = f.srv.Close()
		<-served
	})
	t.Setenv(`DOCKER_HOST`, `unix://`+sock)
	f.sock = sock
	return f
}

// handle 注册路由（key 形如 "GET /containers/json"，path 不含版本前缀）。
func (f *fakeEngine) handle(method, path string, fn http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[method+` `+path] = fn
}

// handleJSON 注册直接返回 JSON 的路由。
func (f *fakeEngine) handleJSON(method, path string, status int, v any) {
	f.handle(method, path, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(f.t, w, status, v)
	})
}

// recorded 返回已收到请求的快照（不含 /_ping）。
func (f *fakeEngine) recorded() []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fakeRequest, len(f.requests))
	copy(out, f.requests)
	return out
}

// lastRequest 返回最后一条请求（无请求时为零值）。
func (f *fakeEngine) lastRequest() fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		return fakeRequest{}
	}
	return f.requests[len(f.requests)-1]
}

// serve 分发请求：记录 → 剥离版本前缀 → 查路由表 → 未命中返回 404 错误体。
func (f *fakeEngine) serve(w http.ResponseWriter, r *http.Request) {
	path := versionPrefix.ReplaceAllString(r.URL.Path, `$1`)
	if strings.Compare(path, `/_ping`) != 0 {
		f.mu.Lock()
		f.requests = append(f.requests, fakeRequest{
			Method: r.Method, Path: path, RawQuery: r.URL.RawQuery,
		})
		f.mu.Unlock()
	}
	f.mu.Lock()
	fn := f.routes[r.Method+` `+path]
	f.mu.Unlock()
	if fn == nil {
		writeJSON(f.t, w, http.StatusNotFound,
			map[string]string{`message`: `no such route: ` + r.Method + ` ` + path})
		return
	}
	fn(w, r)
}

// writeJSON 以 JSON 写响应（编码失败直接让测试失败）。
func writeJSON(t *testing.T, w http.ResponseWriter, status int, v any) {
	t.Helper()
	w.Header().Set(`Content-Type`, `application/json`)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("编码伪引擎响应失败: %v", err)
	}
}

// muxFrame 封装一帧 Docker 多路复用流（8 字节帧头 + 载荷）。
// stream 1=stdout，2=stderr（非 TTY 容器日志格式）。
func muxFrame(stream byte, payload string) []byte {
	frame := make([]byte, 8+len(payload))
	frame[0] = stream
	binary.BigEndian.PutUint32(frame[4:8], uint32(len(payload)))
	copy(frame[8:], payload)
	return frame
}

// stubCollect 给 Service 注入即时完成的概览采集替身，避免写操作触发的
// 异步 InvalidateInfo 刷新拖尾到 goleak 检查（采集实现本身单独直测）。
func stubCollect(s *Service) {
	s.info.collect = func(*SystemInfo) (*SystemInfo, error) {
		return &SystemInfo{}, nil
	}
}
