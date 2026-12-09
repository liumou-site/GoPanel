// install_report_test.go 安装期一次性上报：最小载荷、异步完成与静默跳过。
//
// 复用 reporter_test.go 的假统计端（capturedReport）与缓存注入助手；
// 设备 ID 经 setInstallID 注入缓存（跳过落盘，避免测试写仓库目录）。
// 异步 goroutine 的泄漏由包级 TestMain（goleak_test.go）与
// TestReportInstallNoGoroutineLeak 双重把关。
package datashare

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	"go.uber.org/goleak"
)

// waitReportCount 轮询等待统计端收到 n 次上报（超时即失败）。
func waitReportCount(t *testing.T, cap *capturedReport, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		cap.mu.Lock()
		count := cap.count
		cap.mu.Unlock()
		if count >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("3 秒内未收到 %d 次安装状态上报（实际 %d 次）", n, cap.count)
}

// TestReportInstallSendsMinimalStatus 核心口径：安装上报只发安装状态——
// install 事件 + 设备 ID + 注入的版本事实；不带应用清单（安装期数据库未就绪）。
func TestReportInstallSendsMinimalStatus(t *testing.T) {
	fp := fixedFingerprint("install-report-test")
	stubFingerprint(t, fp)
	setInstallID(fp)
	t.Cleanup(func() { setInstallID(``) })

	cap := &capturedReport{}
	server := httptest.NewServer(cap.handler(http.StatusOK))
	t.Cleanup(server.Close)

	ReportInstall(server.URL, BuildInfo{Version: "9.9.9", Channel: "stable", Package: "free"})
	waitReportCount(t, cap, 1)

	req := cap.body
	if strings.Compare(req.Event, statdata.EventInstall) != 0 {
		t.Fatalf("事件应为 install，实际 %q", req.Event)
	}
	if strings.Compare(req.InstallID, fp) != 0 {
		t.Fatalf("InstallID 应为注入的硬件指纹: %q", req.InstallID)
	}
	if strings.Compare(req.Version, "9.9.9") != 0 || strings.Compare(req.Channel, "stable") != 0 || strings.Compare(req.Package, "free") != 0 {
		t.Fatalf("版本事实未按注入值上报: %+v", req)
	}
	if strings.Compare(req.OS, ``) == 0 || strings.Compare(req.Arch, ``) == 0 {
		t.Fatalf("系统 / 架构事实缺失: %+v", req)
	}
	if len(req.Apps) != 0 {
		t.Fatalf("安装上报不应携带应用清单（安装期数据库未就绪）: %+v", req.Apps)
	}
}

// TestReportInstallSkippedWithoutDeviceID 设备 ID 不可用（指纹返回空串）时
// 静默跳过：不发请求——宁可缺失，不上报噪声 ID。
func TestReportInstallSkippedWithoutDeviceID(t *testing.T) {
	stubFingerprint(t, ``)
	setInstallID(``)
	t.Cleanup(func() { setInstallID(``) })

	cap := &capturedReport{}
	server := httptest.NewServer(cap.handler(http.StatusOK))
	t.Cleanup(server.Close)

	ReportInstall(server.URL, BuildInfo{Version: "1.0.0"})

	// 给异步上报留出窗口，确认确实没发
	time.Sleep(150 * time.Millisecond)
	cap.mu.Lock()
	defer cap.mu.Unlock()
	if cap.count != 0 {
		t.Fatalf("设备 ID 不可用时不应上报，实际 %d 次", cap.count)
	}
}

// TestReportInstallTimeoutDoesNotHang 统计端在超时窗口内不响应时：
// 上报在超时窗口内放弃，goroutine 不悬挂、不 panic。
func TestReportInstallTimeoutDoesNotHang(t *testing.T) {
	fp := fixedFingerprint("install-timeout-test")
	setInstallID(fp)
	t.Cleanup(func() { setInstallID(``) })

	originalTimeout := installReportTimeout
	installReportTimeout = 50 * time.Millisecond
	t.Cleanup(func() { installReportTimeout = originalTimeout })

	// 慢统计端：处理耗时远超超时窗口
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-block
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(func() {
		close(block)
		server.Close()
	})

	ReportInstall(server.URL, BuildInfo{Version: "1.0.0"})
	// 超时窗口结束后 goroutine 应已退出；这里只验证不 panic / 不悬挂
	time.Sleep(150 * time.Millisecond)
}

// TestReportInstallNoGoroutineLeak 显式 goroutine 泄漏断言：
// 安装上报的异步 goroutine 在请求完成后退出（显式 goleak.VerifyNone，
// 与包级 TestMain 双重把关）。
func TestReportInstallNoGoroutineLeak(t *testing.T) {
	fp := fixedFingerprint("install-goleak-test")
	setInstallID(fp)
	t.Cleanup(func() { setInstallID(``) })

	cap := &capturedReport{}
	server := httptest.NewServer(cap.handler(http.StatusOK))

	ReportInstall(server.URL, BuildInfo{Version: "1.0.0"})
	waitReportCount(t, cap, 1)
	// 先关掉假统计端（其 Accept 协程不算业务泄漏），再做泄漏检查
	server.Close()
	time.Sleep(100 * time.Millisecond)
	goleak.VerifyNone(t,
		// 假统计端请求残留的取消协程，随连接关闭自然退出，与本包业务无关
		goleak.IgnoreTopFunction("net/http.setRequestCancel.func4"),
	)
}
