//go:build e2e

// statistics_site_e2e_test.go 统计端无头浏览器 E2E（构建标签 e2e，本地手动跑）。
//
// 与单测的区别：起**真实的统计站 HTTP 服务**（gin + SQLite + 真实 SPA 产物），
// 用无头浏览器渲染页面，验证「接口 → 前端 → 用户看到的数字」这条完整链路。
// 单测（httptest）验证不了 JS 渲染与页面装配，这正是本文件存在的意义。
//
// 运行方式（需要本机有可用的无头浏览器）：
//
//	go test -tags e2e ./internal/server/ -run TestStatisticsSiteE2E -v
//
// 浏览器发现（按优先级，都没有则明确跳过、不静默假装通过）：
//  1. lightpanda（Zig 无头浏览器）：LIGHTPANDA_PATH 指定路径，其次 PATH 与
//     /opt/lightpanda/lightpanda —— 测试自己起 `lightpanda serve` 并经 CDP 接入；
//  2. Chrome / Chromium：CHROME_PATH 指定路径，其次 PATH 里的常见可执行名。
//
// 页面产物：优先真实构建产物 frontend/statistics/dist（pnpm build 生成）；
// 产物不存在时退回内联 stub 页，仍走真实 HTTP + 浏览器链路（展示简化、
// 接口与装配语义一致）。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"

	"cnb.cool/liumou178/GoPanel/internal/config"
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// lightpandaCandidates lightpanda 的候选路径（Zig 无头浏览器，CDP 协议）。
var lightpandaCandidates = []string{
	`/opt/lightpanda/lightpanda`,
	`/usr/local/bin/lightpanda`,
}

// chromeCandidates 常见 Chrome / Chromium 可执行名（按优先级）。
var chromeCandidates = []string{
	`chromium`, `chromium-browser`, `google-chrome`, `google-chrome-stable`,
	`chrome`, `chrome-headless-shell`,
}

// browserConn 已就绪的浏览器连接：alloc 把父 ctx 包装成可直接 Run 的浏览器 ctx。
type browserConn struct {
	name  string                                                          // 展示名（日志 / 跳过信息用）
	alloc func(ctx context.Context) (context.Context, context.CancelFunc) // 接入方式
	usage string                                                          // 人类可读的接入方式说明
}

// executableCandidate 在环境变量与候选路径里找可执行文件。
func executableCandidate(t *testing.T, envKey string, candidates []string) string {
	t.Helper()
	if path := strings.TrimSpace(os.Getenv(envKey)); path != `` {
		if _, err := exec.LookPath(path); err != nil {
			t.Fatalf("%s=%s 不可执行: %v", envKey, path, err)
		}
		return path
	}
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate, `/`) {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				return candidate
			}
			continue
		}
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	return ``
}

// startBrowser 按 lightpanda → Chrome 的优先级准备浏览器；都没有返回 ok=false。
func startBrowser(t *testing.T) (*browserConn, bool) {
	t.Helper()
	if path := executableCandidate(t, `LIGHTPANDA_PATH`, lightpandaCandidates); path != `` {
		return startLightpanda(t, path)
	}
	if path := executableCandidate(t, `CHROME_PATH`, chromeCandidates); path != `` {
		return startChrome(t, path)
	}
	return nil, false
}

// startLightpanda 起 `lightpanda serve`（空闲端口）并等待 CDP 端点就绪。
func startLightpanda(t *testing.T, path string) (*browserConn, bool) {
	t.Helper()
	listener, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf("取空闲端口失败: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close() // 只借端口号，交给 lightpanda 绑定（极小概率被抢占，CDP 探活会兜住）

	cmd := exec.Command(path, `serve`, `--port`, fmt.Sprint(port)) // #nosec G204 -- 路径来自本机发现
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err = cmd.Start(); err != nil {
		t.Fatalf("启动 lightpanda 失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	endpoint := fmt.Sprintf(`http://127.0.0.1:%d/`, port)
	if !waitCDPReady(endpoint, 10*time.Second) {
		t.Fatalf("lightpanda CDP 端点 %s 未就绪", endpoint)
	}
	return &browserConn{
		name: `lightpanda`,
		alloc: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return remote.NewAllocator(ctx, endpoint)
		},
		usage: `remote.NewAllocator → lightpanda serve`,
	}, true
}

// startChrome 直接拉起 Chrome / Chromium（ExecAllocator）。
func startChrome(t *testing.T, path string) (*browserConn, bool) {
	t.Helper()
	return &browserConn{
		name: filepath.Base(path),
		alloc: func(ctx context.Context) (context.Context, context.CancelFunc) {
			opts := append(chromedp.DefaultExecAllocatorOptions[:],
				chromedp.ExecPath(path),
				chromedp.Flag(`no-sandbox`, true), // 容器 / root 环境必需
				chromedp.Flag(`disable-gpu`, true),
			)
			return chromedp.NewExecAllocator(ctx, opts...)
		},
		usage: `chromedp.ExecAllocator`,
	}, true
}

// waitCDPReady 轮询 /json/version 直到端点可用。
func waitCDPReady(endpoint string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		resp, err := client.Get(endpoint + `json/version`)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

// stubIndex 无产物时的内联统计页：同样的接口、同样的展示语义（够 E2E 验证链路）。
const stubIndex = `<!doctype html>
<html><head><meta charset="utf-8"><title>GoPanel 统计</title></head>
<body>
  <h1>GoPanel 公共统计</h1>
  <ul id="overview"></ul>
  <ul id="apps"></ul>
  <script>
    Promise.all([
      fetch('/api/statistics/overview').then(r => r.json()),
      fetch('/api/statistics/apps?limit=10').then(r => r.json()),
    ]).then(([overview, apps]) => {
      const o = overview.data || {};
      document.getElementById('overview').innerHTML =
        '<li data-test="installs">' + (o.total_installs ?? '-') + '</li>';
      const list = (apps.data || []).map(a =>
        '<li data-test="app">' + a.name + ' × ' + a.installs + '</li>');
      document.getElementById('apps').innerHTML = list.join('');
      document.body.setAttribute('data-loaded', 'true');
    });
  </script>
</body></html>`

// TestStatisticsSiteE2E 浏览器渲染验证：上报数据后，统计页能把它画出来。
func TestStatisticsSiteE2E(t *testing.T) {
	conn, ok := startBrowser(t)
	if !ok {
		t.Skip("未找到可用的无头浏览器（lightpanda / Chrome / Chromium，可设 LIGHTPANDA_PATH 或 CHROME_PATH）；" +
			"安装后运行：go test -tags e2e ./internal/server/ -run TestStatisticsSiteE2E -v")
	}
	t.Logf("浏览器来源: %s（%s）", conn.name, conn.usage)

	// --- 起真实统计站：SQLite + 迁移 ---
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "stat-e2e.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	settings.ResetStoreSettingsCacheForTest()
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	// 产物目录：优先真实构建产物，缺失时写 stub 页（链路等价，展示简化）
	assetsDir := filepath.Join(`..`, `..`, `frontend`, `statistics`, `dist`)
	usingStub := false
	if _, err := os.Stat(filepath.Join(assetsDir, `index.html`)); err != nil {
		assetsDir = t.TempDir()
		if werr := os.WriteFile(filepath.Join(assetsDir, `index.html`), []byte(stubIndex), 0o644); werr != nil {
			t.Fatalf("写 stub 页失败: %v", werr)
		}
		usingStub = true
		t.Logf("未检测到 statistics 前端产物，使用内联 stub 页（pnpm build 后可测真实 SPA）")
	} else {
		t.Logf("使用真实构建产物: %s", assetsDir)
	}

	e := NewStatisticsSite(StatisticsSiteOptions{AssetsDir: assetsDir})
	srv := httptest.NewServer(e)
	defer srv.Close()

	// 种子：走真实上报接口（幂等键 install_id），两台实例共装两个应用
	report := func(id, app string) {
		payload := statdata.ReportRequest{
			InstallID: id, Version: `1.2.3`, Channel: `stable`, OS: `linux`, Arch: `amd64`,
			Apps: []statdata.ReportApp{{Ident: app, Name: app, Version: `1.0`}},
		}
		raw, merr := json.Marshal(payload)
		if merr != nil {
			t.Fatalf("序列化种子数据失败: %v", merr)
		}
		resp, rerr := http.Post(srv.URL+`/api/statistics/report`, `application/json`, strings.NewReader(string(raw)))
		if rerr != nil {
			t.Fatalf("种子上报失败: %v", rerr)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("种子上报返回 %d", resp.StatusCode)
		}
	}
	report(`e2e-0001`, `Redis`)
	report(`e2e-0002`, `Redis`)
	report(`e2e-0002`, `Nginx`)

	// --- 无头浏览器渲染 ---
	browserCtx, cancelAlloc := conn.alloc(t.Context())
	defer cancelAlloc()
	tabCtx, cancelTab := chromedp.NewContext(browserCtx)
	defer cancelTab()
	ctx, cancelTimeout := context.WithTimeout(tabCtx, 30*time.Second)
	defer cancelTimeout()

	if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL+`/`)); err != nil {
		t.Fatalf("打开统计页失败: %v", err)
	}
	if usingStub {
		// stub 页装配完成后置 data-loaded，随后可精确断言
		if _, err := chromedp.Run(ctx, chromedp.WaitVisible(chromedp.CSS(`body[data-loaded="true"]`))); err != nil {
			t.Fatalf("stub 页数据装配超时: %v", err)
		}
		installs, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS(`[data-test="installs"]`)))
		if err != nil {
			t.Fatalf("读取概览安装数失败: %v", err)
		}
		if strings.TrimSpace(installs) != `2` {
			t.Fatalf("概览安装次数应为 2（两台实例），实际 %q", installs)
		}
	} else {
		// 真实 SPA：等待排行区渲染出种子应用名（echarts 异步渲染，轮询正文更稳）
		if err := waitBodyContains(ctx, `Redis`, 20*time.Second); err != nil {
			t.Fatalf("等待页面渲染超时: %v", err)
		}
	}
	bodyText, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS(`body`)))
	if err != nil {
		t.Fatalf("读取页面文本失败: %v", err)
	}
	for _, name := range []string{`Redis`, `Nginx`} {
		if !strings.Contains(bodyText, name) {
			t.Fatalf("应用排行应包含 %s；页面文本: %s", name, bodyText)
		}
	}
}

// waitBodyContains 轮询等待页面正文出现指定文本（SPA 异步渲染没有稳定的选择器可等）。
func waitBodyContains(ctx context.Context, sub string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		bodyText, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS(`body`)))
		if err == nil && strings.Contains(bodyText, sub) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("页面正文 %q 超时未出现（最后内容: %.200s）", sub, bodyText)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
