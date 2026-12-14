package upgrade

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

// Service.Check() 对开发 / 稳定通道的集成判定（读取 provider meta 后的比较与文案）。

// devReleaseServer 起一个只响应 Releases 接口的测试服务器
func devReleaseServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// devCheckService 构造一个开发通道、linux 二进制的升级服务。
//
// host 指向站点侧 Releases 接口（公开仓库无需令牌的读取路径），token 为空即
// 复现「未配置 GOPANEL_UPGRADE_TOKEN」的默认部署形态。通过环境变量设定后走
// Service.Check() 内部的 init()→LoadConfig()，保证测的是真实装配路径。
func devCheckService(t *testing.T, host, buildDate string) *Service {
	t.Helper()
	return devCheckServiceWithToken(t, host, buildDate, ``)
}

// devCheckServiceWithToken 在 devCheckService 基础上显式指定访问令牌
func devCheckServiceWithToken(t *testing.T, host, buildDate, token string) *Service {
	t.Helper()
	t.Setenv(envChannel, ChannelDev)
	t.Setenv(envToken, token)
	t.Setenv(envWebHost, host)
	// API Host 指向不可达地址：无令牌的默认路径不得依赖 OpenAPI
	t.Setenv(envAPIHost, `http://127.0.0.1:1`)
	t.Setenv(envVersion, `dev`)
	t.Setenv(envBuildDate, buildDate)
	t.Setenv(envDisabled, ``)
	// 隔离配置目录：避免宿主上已持久化的 upgrade_channel.json 覆盖测试指定的通道
	origDir := configDirFn
	dir := t.TempDir()
	configDirFn = func() string { return dir }
	t.Cleanup(func() { configDirFn = origDir })
	return &Service{}
}

func TestCheckDevReportsNewBuild(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("Windows 文件锁/权限位语义不同（目标环境 Linux），Windows 下跳过")
	}
	srv := devReleaseServer(t, devReleaseJSON)
	// 当前构建日期早于发布方附件时间 → 有新构建
	svc := devCheckService(t, srv.URL, "2026-09-29T05:00:00Z")

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("应提示有新构建，message=%q", info.Message)
	}
	if info.LatestBuiltAt == 0 || info.CurrentBuildAt == 0 {
		t.Fatalf("应填充两个时间戳，实际 %d / %d", info.CurrentBuildAt, info.LatestBuiltAt)
	}
	if strings.Compare(info.TimeSource, timeSourceAsset) != 0 {
		t.Fatalf("时间来源应为 asset，实际 %q", info.TimeSource)
	}
	if strings.Compare(info.Channel, ChannelDev) != 0 {
		t.Fatalf("通道应为 dev，实际 %q", info.Channel)
	}
	if !strings.Contains(info.DownloadURL, "/dev/") {
		t.Fatalf("下载地址应指向 dev 标签，实际 %q", info.DownloadURL)
	}
}

func TestCheckDevUpToDate(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	// 当前构建晚于发布方附件时间 → 已是最新
	svc := devCheckService(t, srv.URL, "2026-10-01T05:00:00Z")

	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("不应提示有新构建，message=%q", info.Message)
	}
	if !strings.Contains(info.Message, "已是最新构建") {
		t.Fatalf("文案应说明已是最新，实际 %q", info.Message)
	}
}

// TestCheckDevWithoutTokenUsesPublicEndpoint 未配置令牌时走站点侧公开接口，
// 仍能读到发布时间并正确判定（这是 ISSUE #262 的核心诉求）
func TestCheckDevWithoutTokenUsesPublicEndpoint(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	// 当前构建日期早于发布方附件时间 → 应提示有新构建，且不需要任何令牌
	svc := devCheckService(t, srv.URL, "2026-09-29T05:00:00Z")

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("无令牌也应能判断出新构建，message=%q", info.Message)
	}
	if info.LatestBuiltAt == 0 {
		t.Fatal("无令牌也应填充发布方时间戳")
	}
	if strings.Compare(info.TimeSource, timeSourceAsset) != 0 {
		t.Fatalf("时间来源应为 asset，实际 %q", info.TimeSource)
	}
	if strings.Contains(info.Message, "GOPANEL_UPGRADE_TOKEN") {
		t.Fatalf("文案不应再提令牌要求，实际 %q", info.Message)
	}
}

// TestCheckDevWithoutTokenUpToDate 未配置令牌时的「已是最新」判定
func TestCheckDevWithoutTokenUpToDate(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	svc := devCheckService(t, srv.URL, "2026-10-01T05:00:00Z")

	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("不应提示有新构建，message=%q", info.Message)
	}
	if !strings.Contains(info.Message, "已是最新构建") {
		t.Fatalf("文案应说明已是最新，实际 %q", info.Message)
	}
}

// TestCheckDevPublicEndpointUnavailable 公开接口不可用且无令牌时，
// 明确提示「无法判断」而不是假装已是最新
func TestCheckDevPublicEndpointUnavailable(t *testing.T) {
	svc := devCheckService(t, "http://127.0.0.1:1", "2026-09-30T05:00:00Z")

	info := svc.Check()
	if info.HasUpdate {
		t.Fatal("读取失败时不应假装有新构建")
	}
	if !strings.Contains(info.Message, "失败") {
		t.Fatalf("应明确提示读取失败，实际 %q", info.Message)
	}
}

// TestCheckDevFallsBackToTokenOpenAPI 公开接口不可用但配了令牌时，
// 回退到带令牌的 OpenAPI
func TestCheckDevFallsBackToTokenOpenAPI(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	svc := devCheckServiceWithToken(t, "http://127.0.0.1:1", "2026-09-29T05:00:00Z", `test-token`)
	// 公开接口不可达，改用可达的 OpenAPI 地址
	t.Setenv(envAPIHost, srv.URL)

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("回退 OpenAPI 后应能判断出新构建，message=%q", info.Message)
	}
	if strings.Compare(info.TimeSource, timeSourceAsset) != 0 {
		t.Fatalf("时间来源应为 asset，实际 %q", info.TimeSource)
	}
}

func TestCheckDevUnknownCurrentBuildDate(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	// 当前构建日期未知（本地调试构建）→ 仍提示有新构建，但说明判据不足
	svc := devCheckService(t, srv.URL, "")

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("构建日期未知时应提示有新构建，message=%q", info.Message)
	}
	if info.CurrentBuildAt != 0 {
		t.Fatalf("构建日期未知时 CurrentBuildAt 应为 0，实际 %d", info.CurrentBuildAt)
	}
	if !strings.Contains(info.Message, "未记录构建日期") {
		t.Fatalf("文案应说明判据不足，实际 %q", info.Message)
	}
}

// TestCheckDevSameBuildWithinUploadSkew 线上实测场景（2026-10-01）：当前构建
// 10:25:22Z、发布方附件上传完成 10:29:55Z —— 差值为流水线时长（< 判同窗口），
// 应视为同一构建，不提示更新（升级到最新后不再出现永远追不平的「发现新构建」）。
func TestCheckDevSameBuildWithinUploadSkew(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	// devReleaseJSON 附件上传完成于 2026-09-30T07:19:46Z
	svc := devCheckService(t, srv.URL, "2026-09-30T07:15:00Z") // 早 4 分 46 秒

	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("上传偏移窗口内应视为同一构建，message=%q", info.Message)
	}
	if !strings.Contains(info.Message, "已是最新构建") {
		t.Fatalf("文案应说明已是最新，实际 %q", info.Message)
	}
}

// TestCheckDevSameDayDateOnly 老构建只有日期部分、与发布方同一天 → 视为同一构建
func TestCheckDevSameDayDateOnly(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON)
	// 老构建只有日期部分、与发布方同一天 → 视为同一构建，不提示更新
	svc := devCheckService(t, srv.URL, "2026-09-30")

	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("同日不应提示有新构建，message=%q", info.Message)
	}
}

// stableReleaseJSON 稳定通道的发布列表（含正式版与预发布版）
const stableReleaseJSON = `[
  {"tag_name": "v5.5.0", "prerelease": true, "body": "预发布"},
  {"tag_name": "v5.4.1", "prerelease": false, "body": "正式版发布说明"},
  {"tag_name": "v5.4.0", "prerelease": false, "body": "更旧的正式版"}
]`

// TestDetectLatestStableWithoutToken 稳定通道未配置令牌时也应能从站点侧
// Releases 接口拿到版本号与发布说明（公开仓库无需认证）
func TestDetectLatestStableWithoutToken(t *testing.T) {
	srv := devReleaseServer(t, stableReleaseJSON)
	t.Setenv(envChannel, ChannelStable)
	t.Setenv(envToken, ``)
	t.Setenv(envWebHost, srv.URL)
	// APIHost 指向不可达地址：站点侧接口失败且无令牌时直接报错，不存在其它回退渠道
	t.Setenv(envAPIHost, `http://127.0.0.1:1`)
	t.Setenv(envDisabled, ``)
	svc := &Service{}
	svc.init() // 经真实装配路径装载 cfg（WebHost / Token 均来自环境变量）

	release, source, err := svc.detectLatest(ChannelStable)
	if err != nil {
		t.Fatalf("无令牌也应走通公开接口，实际报错 %v", err)
	}
	if strings.Compare(release.Version, `5.4.1`) != 0 {
		t.Fatalf("应取最高正式版 5.4.1，实际 %q", release.Version)
	}
	if strings.Compare(release.Tag, `v5.4.1`) != 0 {
		t.Fatalf("应带回发布标签原文 v5.4.1，实际 %q", release.Tag)
	}
	if strings.Compare(release.Body, `正式版发布说明`) != 0 {
		t.Fatalf("应带回发布说明，实际 %q", release.Body)
	}
	if strings.Compare(source, SourceCNBAPI) != 0 {
		t.Fatalf("来源应为 %q，实际 %q", SourceCNBAPI, source)
	}
}
