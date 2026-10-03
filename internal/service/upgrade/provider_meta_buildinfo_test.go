package upgrade

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// provider_meta_buildinfo_test.go BUILD_DATE 附件通道：发布方真实构建时间的
// 获取与比较（timeSourceBuildInfo 主判据、不可用时退回附件上传时间）。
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
// （未随发布上传 / 404）退回附件上传时间 + 判同窗口的既有口径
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
