// reporter_test.go 上报器：载荷组装、HTTP 行为、状态记录与循环起停。
//
// 上报走的是包内全局（settings 缓存 / 安装 ID 缓存 / 应用清单来源），
// 每个用例先快照、后恢复，避免相互污染；统计端用 httptest 假服务替代。
package datashare

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	sharedata "cnb.cool/liumou178/GoPanel/internal/model/datashare"
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
)

// capturedReport 假统计端捕获到的一次上报。
type capturedReport struct {
	mu     sync.Mutex
	header http.Header
	body   statdata.ReportRequest
	count  int
}

// handler 返回统计端的 /api/statistics/report 处理器（记录并按 code 响应）。
func (c *capturedReport) handler(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var payload statdata.ReportRequest
		_ = json.NewDecoder(r.Body).Decode(&payload)
		c.mu.Lock()
		c.header = r.Header.Clone()
		c.body = payload
		c.count++
		c.mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"code":0}`))
	}
}

// settingsSnapshot 数据共享设置的快照（测试前后各取一次，保证用例互不污染）。
type settingsSnapshot struct {
	cache  *sharedata.Settings
	loaded bool
}

// takeSettings 快照当前设置缓存。
func takeSettings() settingsSnapshot {
	settingsMu.RLock()
	defer settingsMu.RUnlock()
	return settingsSnapshot{cache: settingsCache, loaded: settingsLoaded}
}

// restoreSettings 恢复设置快照。
func (s settingsSnapshot) restore() {
	settingsMu.Lock()
	settingsCache = s.cache
	settingsLoaded = s.loaded
	settingsMu.Unlock()
}

// forceSettings 直接改写设置缓存（同包测试专用，绕过 KV）。
func forceSettings(share bool, remote string) {
	settingsMu.Lock()
	settingsCache = &sharedata.Settings{Share: share, RemoteURL: remote, UpdatedAt: time.Now().Unix()}
	settingsLoaded = true
	settingsMu.Unlock()
}

// setInstallID 直接注入安装 ID 缓存（跳过落盘，避免测试写仓库目录）。
func setInstallID(id string) {
	installMu.Lock()
	installVal = id
	installMu.Unlock()
}

// newTestReporter 构造独立于单例的上报器（不触碰 Svc 全局）。
func newTestReporter(apps AppSourceFunc) *Reporter {
	return &Reporter{httpc: &http.Client{Timeout: 2 * time.Second}, appsSource: apps}
}

// testApps 应用清单来源（短小固定）。
func testApps() []statdata.ReportApp {
	return []statdata.ReportApp{
		{Ident: `Redis`, Name: `Redis`, RepoKey: `official`, Version: `7.2`},
		{Ident: `nginx`, Name: `Nginx`, RepoKey: `official`, Version: `1.25`},
	}
}

// TestBuildPayload 载荷字段完整，应用清单来自注入来源并截断到上限。
func TestBuildPayload(t *testing.T) {
	r := newTestReporter(testApps)
	payload := r.buildPayload(`install-1234`, statdata.EventInstall)
	if strings.Compare(payload.InstallID, `install-1234`) != 0 || strings.Compare(payload.Event, statdata.EventInstall) != 0 {
		t.Fatalf("载荷标识/事件不符: %+v", payload)
	}
	if strings.Compare(payload.AppKey, DefaultAppKey) != 0 {
		t.Fatalf("AppKey 应为 %s，实际 %s", DefaultAppKey, payload.AppKey)
	}
	// 运行时事实直接映射 runtime 包的值
	if strings.Compare(payload.OS, runtimeGOOS()) != 0 || strings.Compare(payload.Arch, runtimeGOARCH()) != 0 {
		t.Fatalf("os/arch 应映射 runtime 值: %+v", payload)
	}
	// 版本等构建期事实来自装配层注入的 buildInfo（测试进程未注入时为空，字段映射正确即可）
	if strings.Compare(payload.Version, buildInfo.Version) != 0 || strings.Compare(payload.Channel, buildInfo.Channel) != 0 || strings.Compare(payload.Package, buildInfo.Package) != 0 {
		t.Fatalf("构建期事实应与注入的 buildInfo 一致: %+v vs %+v", payload, buildInfo)
	}
	if len(payload.Apps) != 2 || strings.Compare(payload.Apps[0].Ident, `Redis`) != 0 {
		t.Fatalf("应用清单应来自注入来源: %+v", payload.Apps)
	}

	// 截断：超过 maxReportApps 只带上限条数
	r.appsSource = func() []statdata.ReportApp {
		out := make([]statdata.ReportApp, 0, maxReportApps+50)
		for i := 0; i < maxReportApps+50; i++ {
			out = append(out, statdata.ReportApp{Ident: `app`})
		}
		return out
	}
	if got := len(r.buildPayload(`id`, statdata.EventHeartbeat).Apps); got != maxReportApps {
		t.Fatalf("应用清单应截断到 %d，实际 %d", maxReportApps, got)
	}
}

// TestReportNowSuccess 上报成功：真发 HTTP、状态转好、载荷与请求头符合约定。
func TestReportNowSuccess(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	captured := &capturedReport{}
	srv := httptest.NewServer(captured.handler(http.StatusOK))
	defer srv.Close()
	forceSettings(true, srv.URL)
	setInstallID(strings.Repeat(`a`, 32))
	t.Cleanup(resetInstallID)

	r := newTestReporter(testApps)
	if !r.ReportNow(t.Context(), statdata.EventUpgrade) {
		t.Fatalf("上报应成功")
	}
	if strings.Compare(captured.body.InstallID, strings.Repeat(`a`, 32)) != 0 || strings.Compare(captured.body.Event, statdata.EventUpgrade) != 0 {
		t.Fatalf("到达统计端的载荷不符: %+v", captured.body)
	}
	if got := captured.header.Get(`User-Agent`); !strings.HasPrefix(got, `GoPanel/`) {
		t.Fatalf("User-Agent 应为 GoPanel/ 前缀，实际 %q", got)
	}
	status := r.Status()
	if status.LastReportAt == 0 || strings.Compare(status.LastError, ``) != 0 || !status.RankEnabled {
		t.Fatalf("成功后状态应转好: %+v", status)
	}
}

// TestReportNowServerReject 统计端非 200：失败留痕（含状态码与截断）、商店排序关闭。
func TestReportNowServerReject(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	// 500 + 超长响应体：验证错误信息含状态码、正文被 snippet 截断
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat(`x`, 500)))
	}))
	defer srv.Close()
	forceSettings(true, srv.URL)
	setInstallID(strings.Repeat(`b`, 32))
	t.Cleanup(resetInstallID)

	r := newTestReporter(testApps)
	if r.ReportNow(t.Context(), statdata.EventHeartbeat) {
		t.Fatal("统计端 500 时上报应判定失败")
	}
	status := r.Status()
	if status.LastReportAt != 0 || strings.Compare(status.LastError, ``) == 0 {
		t.Fatalf("失败后应留下错误状态: %+v", status)
	}
	if !strings.Contains(status.LastError, `500`) {
		t.Fatalf("错误信息应包含状态码: %q", status.LastError)
	}
	if !strings.HasSuffix(status.LastError, `…`) {
		t.Fatalf("超长响应体应被截断（snippet）: %q", status.LastError)
	}
	if status.RankEnabled {
		t.Fatal("统计端不可用时应关闭商店排序")
	}
}

// TestReportNowConnFailure 统计端不可达：失败静默留痕，不打断调用方。
func TestReportNowConnFailure(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close() // 立即关闭，拿到一个必然连接失败的地址
	forceSettings(true, srv.URL)
	setInstallID(strings.Repeat(`c`, 32))
	t.Cleanup(resetInstallID)

	r := newTestReporter(testApps)
	if r.ReportNow(t.Context(), statdata.EventHeartbeat) {
		t.Fatal("连接失败应判定为未上报")
	}
	if status := r.Status(); strings.Compare(status.LastError, ``) == 0 {
		t.Fatalf("连接失败应留下错误状态: %+v", status)
	}
}

// TestReportNowSkipsWhenShareOff 数据共享关闭：不发请求、直接返回未上报。
func TestReportNowSkipsWhenShareOff(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	captured := &capturedReport{}
	srv := httptest.NewServer(captured.handler(http.StatusOK))
	defer srv.Close()
	forceSettings(false, srv.URL)
	setInstallID(strings.Repeat(`d`, 32))
	t.Cleanup(resetInstallID)

	r := newTestReporter(testApps)
	if r.ReportNow(t.Context(), statdata.EventHeartbeat) {
		t.Fatal("数据共享关闭时应跳过上报")
	}
	if captured.count != 0 {
		t.Fatalf("关闭共享不应发出请求，实际发出 %d 次", captured.count)
	}
}

// TestReportNowSkipsWithoutInstallID 安装 ID 不可用：宁可不报（避免每次都变的噪声身份）。
func TestReportNowSkipsWithoutInstallID(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	captured := &capturedReport{}
	srv := httptest.NewServer(captured.handler(http.StatusOK))
	defer srv.Close()
	forceSettings(true, srv.URL)
	// 切到临时目录并用同名文件占位 `data`：InstallID 读不到也写不进 → 返回空串
	t.Chdir(t.TempDir())
	if err := os.WriteFile(`data`, []byte(`not a dir`), 0o644); err != nil {
		t.Fatalf("占位 data 失败: %v", err)
	}
	resetInstallID()

	r := newTestReporter(testApps)
	if r.ReportNow(t.Context(), statdata.EventHeartbeat) {
		t.Fatal("缺少安装 ID 应跳过上报")
	}
	if captured.count != 0 {
		t.Fatalf("缺少安装 ID 不应发出请求，实际发出 %d 次", captured.count)
	}
}

// TestLoopStopsWhenShareDisabled 心跳循环在共享关闭时自动退出（goleak 兜底验证无残留）。
func TestLoopStopsWhenShareDisabled(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	oldDelay, oldInterval := FirstDelay, Interval
	t.Cleanup(func() { FirstDelay, Interval = oldDelay, oldInterval })
	FirstDelay, Interval = 10*time.Millisecond, time.Hour

	forceSettings(false, `http://127.0.0.1:1`)
	r := newTestReporter(testApps)
	r.Start()
	if !r.started {
		t.Fatal("Start 应置启动标记")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.RLock()
		stopped := !r.started
		r.mu.RUnlock()
		if stopped {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("共享关闭后循环应在首次触发时退出")
}

// TestStartIdempotent Start 幂等：重复调用只置一次启动标记；
// 共享关闭时循环在首次触发即退出（goroutine 无残留由 goleak 兜底）。
func TestStartIdempotent(t *testing.T) {
	snap := takeSettings()
	defer snap.restore()
	oldDelay, oldInterval := FirstDelay, Interval
	t.Cleanup(func() { FirstDelay, Interval = oldDelay, oldInterval })
	// 共享先关：循环 10ms 后首次触发即退出，不会常驻
	FirstDelay, Interval = 10*time.Millisecond, time.Hour
	forceSettings(false, `http://127.0.0.1:1`)

	r := newTestReporter(testApps)
	r.Start()
	r.Start()
	r.mu.RLock()
	started := r.started
	r.mu.RUnlock()
	if !started {
		t.Fatal("Start 后应处于启动状态")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.RLock()
		stopped := !r.started
		r.mu.RUnlock()
		if stopped {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("共享关闭后循环应退出")
}
