package upgrade

import (
	"net/http"
	"net/http/httptest"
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
	return &Service{}
}

func TestCheckDevReportsNewBuild(t *testing.T) {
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
	if info.TimeSource != timeSourceAsset {
		t.Fatalf("时间来源应为 asset，实际 %q", info.TimeSource)
	}
	if info.Channel != ChannelDev {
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
	if info.TimeSource != timeSourceAsset {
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
	if info.TimeSource != timeSourceAsset {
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

	version, notes, source, err := svc.detectLatest(ChannelStable)
	if err != nil {
		t.Fatalf("无令牌也应走通公开接口，实际报错 %v", err)
	}
	if version != `5.4.1` {
		t.Fatalf("应取最高正式版 5.4.1，实际 %q", version)
	}
	if notes != `正式版发布说明` {
		t.Fatalf("应带回发布说明，实际 %q", notes)
	}
	if source != SourceCNBAPI {
		t.Fatalf("来源应为 %q，实际 %q", SourceCNBAPI, source)
	}
}

// buildInfoServer 同时服务 Releases JSON 与 BUILD_DATE 附件的测试服务器
func buildInfoServer(t *testing.T, releaseBody, buildDate string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/`+buildDateAssetName) {
			_, _ = w.Write([]byte(buildDate))
			return
		}
		_, _ = w.Write([]byte(releaseBody))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestCheckDevUsesBuildInfoTime 发布方发布 BUILD_DATE 附件时，判据切换为
// 发布方**真实构建时间**，与本机构建时间精确比较 —— 附件上传完成时间比构建
// 时间晚一个流水线时长（实测可达约 20 分钟），按它比较会把最新构建误判为新构建。
func TestCheckDevUsesBuildInfoTime(t *testing.T) {
	uploadAt := "2026-10-01T11:51:18Z" // 附件上传完成（比构建晚约 21 分钟）
	buildAt := "2026-10-01T11:30:00Z"  // 发布方真实构建时间
	releaseBody := strings.Replace(devReleaseJSON, "2026-09-30T07:19:46Z", uploadAt, 1)
	srv := buildInfoServer(t, releaseBody, buildAt)

	// 当前构建与发布方构建**同一时刻**：按上传时间会误判 +21 分钟新构建，按构建时间应为已是最新
	svc := devCheckService(t, srv.URL, buildAt)
	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("同一构建时间不应提示更新，message=%q", info.Message)
	}
	if info.TimeSource != timeSourceBuildInfo {
		t.Fatalf("时间来源应为 build_info，实际 %q", info.TimeSource)
	}

	// 当前构建比发布方早 1 分钟 → 有新构建
	svc2 := devCheckService(t, srv.URL, "2026-10-01T11:29:00Z")
	info2 := svc2.Check()
	if !info2.HasUpdate {
		t.Fatalf("发布方构建时间更新时应有新构建，message=%q", info2.Message)
	}
}

// TestCheckDevFallsBackToUploadTimeWithoutBuildInfo 构建时间附件不可用时
// （老构建 / 404）退回附件上传时间 + 判同窗口的既有口径
func TestCheckDevFallsBackToUploadTimeWithoutBuildInfo(t *testing.T) {
	srv := devReleaseServer(t, devReleaseJSON) // 同一响应：BUILD_DATE 路径返回 JSON → 解析失败
	svc := devCheckService(t, srv.URL, "2026-09-29T05:00:00Z")

	info := svc.Check()
	if !info.HasUpdate {
		t.Fatalf("无构建时间附件时按上传时间判断，message=%q", info.Message)
	}
	if info.TimeSource != timeSourceAsset {
		t.Fatalf("时间来源应为 asset，实际 %q", info.TimeSource)
	}
}

// TestFetchDevBuildDate BUILD_DATE 附件解析：合法 / 非法 / 错误页
func TestFetchDevBuildDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get(`case`) {
		case `ok`:
			_, _ = w.Write([]byte("2026-10-01T11:30:00Z\n"))
		case `html`:
			_, _ = w.Write([]byte(`<html>404 Not Found</html>`))
		case `garbage`:
			_, _ = w.Write([]byte(`not-a-time`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	if at, ok := fetchDevBuildDate(srv.URL + `?case=ok`); !ok || at.IsZero() {
		t.Fatalf("合法 RFC3339 应解析成功，实际 ok=%v at=%v", ok, at)
	}
	for _, c := range []string{`html`, `garbage`, `missing`} {
		if _, ok := fetchDevBuildDate(srv.URL + `?case=` + c); ok {
			t.Fatalf("%s 场景不应解析成功", c)
		}
	}
}

// TestCheckDevUsesBodyBuildDate BUILD_DATE 附件缺失（真实线上发生过：上传链路
// 停滞导致附件缺失）时，Release 描述的 build-date 行作为兜底判据 —— 描述随
// patch-release 原子更新，不依赖附件上传链路。
// （2026-10-03 起新发布的 dev 描述改展示提交信息、不再写该行，本用例守的是
// 对老发布的兼容解析能力。）
func TestCheckDevUsesBodyBuildDate(t *testing.T) {
	uploadAt := "2026-10-01T12:53:47Z" // 附件上传完成（比构建晚 41 分钟）
	buildAt := "2026-10-01T12:12:45Z"  // 发布方真实构建时间
	releaseBody := strings.Replace(devReleaseJSON, `"updated_at": "2026-09-30T04:37:12Z"`,
		`"updated_at": "2026-09-30T04:37:12Z", "body": "build-date: `+buildAt+`"`, 1)
	releaseBody = strings.Replace(releaseBody, "2026-09-30T07:19:46Z", uploadAt, 1)
	srv := devReleaseServer(t, releaseBody) // 同一响应：BUILD_DATE 路径拿到 JSON → 解析失败 → 走 body

	// 当前构建与发布方构建同一时刻 → 已是最新（按上传时间会误判 +41 分钟）
	svc := devCheckService(t, srv.URL, buildAt)
	info := svc.Check()
	if info.HasUpdate {
		t.Fatalf("同一构建时间不应提示更新，message=%q", info.Message)
	}
	if info.TimeSource != timeSourceBuildInfo {
		t.Fatalf("时间来源应为 build_info（描述通道），实际 %q", info.TimeSource)
	}
}

// TestBuildDateFromBody 描述解析：合法行 / 非法值 / 无该行
func TestBuildDateFromBody(t *testing.T) {
	if at, ok := buildDateFromBody("说明文字\nbuild-date: 2026-10-01T12:12:45Z\n其他"); !ok || at.IsZero() {
		t.Fatalf("应解析出构建时间，实际 ok=%v at=%v", ok, at)
	}
	if _, ok := buildDateFromBody("build-date: 不是时间"); ok {
		t.Fatal("非法时间应解析失败")
	}
	if _, ok := buildDateFromBody("普通描述，没有构建时间行"); ok {
		t.Fatal("无 build-date 行应返回 false")
	}
}
