// preview_test.go 升级预览取数的纯逻辑测试：升级包体积探测、分区空间判定、
// 发布标签发布时间解析。都是不落盘、不改状态的函数，可独立验证。
package upgrade

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestProbePackageSizeByHead HEAD 给出 Content-Length 时直接取用（正常路径）
func TestProbePackageSizeByHead(t *testing.T) {
	const size int64 = 24 << 20
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(`Content-Length`, strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if got := probePackageSize(srv.URL + `/GoPanel-linux-amd64.tar.gz`); got != size {
		t.Fatalf("HEAD 探测体积应为 %d，实际 %d", size, got)
	}
}

// TestProbePackageSizeByRange HEAD 不被支持时退回 Range 读总长，
// 且不能把「这一小段的 1 字节」误当总体积
func TestProbePackageSizeByRange(t *testing.T) {
	const size int64 = 12345678
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.Method, http.MethodHead) == 0 {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if strings.Compare(r.Header.Get(`Range`), `bytes=0-0`) != 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set(`Content-Range`, `bytes 0-0/`+strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte{0})
	}))
	defer srv.Close()

	if got := probePackageSize(srv.URL + `/GoPanel-linux-amd64.tar.gz`); got != size {
		t.Fatalf("Range 探测体积应为 %d，实际 %d", size, got)
	}
}

// TestProbePackageSizeUnknown 两种探测都失败时返回 0（前端显示「未知」而非瞎猜）
func TestProbePackageSizeUnknown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	if got := probePackageSize(srv.URL + `/missing.tar.gz`); got != 0 {
		t.Fatalf("探测失败应返回 0，实际 %d", got)
	}
}

// TestPreviewDisk 分区空间判定：足量 / 不足 / 体积未知 / 剩余空间取不到四种口径
func TestPreviewDisk(t *testing.T) {
	original := freeDiskSpaceFn
	defer func() { freeDiskSpaceFn = original }()
	binaryPath := filepath.Join(`opt`, `gopanel`, `GoPanel`)

	freeDiskSpaceFn = func(string) (int64, error) { return 200 << 20, nil }
	enough := previewDisk(binaryPath, 10<<20)
	if strings.Compare(enough.Dir, filepath.Dir(binaryPath)) != 0 {
		t.Fatalf("落盘目录应为程序所在目录，实际 %q", enough.Dir)
	}
	if enough.Required != 10<<20+diskSpaceReserve {
		t.Fatalf("需求量应为体积 + 预留，实际 %d", enough.Required)
	}
	if !enough.Enough {
		t.Fatal("剩余 200MB、需要 74MB 时应判定空间足够")
	}

	short := previewDisk(binaryPath, 300<<20)
	if short.Enough {
		t.Fatal("需要 364MB 而只剩 200MB 时应判定空间不足")
	}

	unknownSize := previewDisk(binaryPath, 0)
	if unknownSize.Required != 0 || !unknownSize.Enough {
		t.Fatalf("体积未知时不应估算需求也不应拦截，实际 %+v", unknownSize)
	}

	freeDiskSpaceFn = func(string) (int64, error) { return 0, errors.New(`不支持`) }
	unknownFree := previewDisk(binaryPath, 10<<20)
	if unknownFree.Free != 0 || !unknownFree.Enough {
		t.Fatalf("剩余空间取不到时不应拦截，实际 %+v", unknownFree)
	}
}

// TestReleasePublishedAt 发布标签时间：更新时间优先、创建时间兜底、都空为零值
func TestReleasePublishedAt(t *testing.T) {
	want, err := time.Parse(time.RFC3339, `2026-11-16T01:02:03Z`)
	if err != nil {
		t.Fatalf("测试数据时间非法: %v", err)
	}
	updated := releasePublishedAt(apiRelease{
		UpdatedAt: `2026-11-16T01:02:03Z`,
		CreatedAt: `2026-11-01T00:00:00Z`,
	})
	if !updated.Equal(want) {
		t.Fatalf("应取更新时间，实际 %s", updated)
	}
	created := releasePublishedAt(apiRelease{CreatedAt: `2026-11-01T00:00:00Z`})
	if created.IsZero() {
		t.Fatal("缺更新时间时应退回创建时间")
	}
	if !releasePublishedAt(apiRelease{}).IsZero() {
		t.Fatal("两个时间都缺时应返回零值")
	}
}

// TestPreviewAssemblesSides 预览装配：检查结果 → 新旧两侧 → 分区空间。
//
// 检查结果与「当前侧」与部署形态无关，任何平台都断言；附件体积探测与空间需求
// 只在线性平台上走得到（method() 在非 linux 恒为 manual，没有发布附件），
// 非 linux 反过来断言「不可在线升级」，避免把平台差异漏测。
func TestPreviewAssemblesSides(t *testing.T) {
	const packageSize int64 = 8 << 20
	const releaseJSON = `[{"tag_name":"v5.5.0","prerelease":false,"body":"修复若干问题",
		"updated_at":"2026-11-16T01:02:03Z","created_at":"2026-11-01T00:00:00Z",
		"assets":[{"name":"GoPanel-linux-amd64.tar.gz","created_at":"2026-11-16T01:02:03Z"}]}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 附件下载路径与 Releases 列表共用一台服务，按路径区分
		if strings.Contains(r.URL.Path, `/releases/download/`) {
			w.Header().Set(`Content-Length`, strconv.FormatInt(packageSize, 10))
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write([]byte(releaseJSON))
	}))
	defer srv.Close()

	// 配置目录隔离到临时目录：/etc/gopanel 里可能有本机运行留下的通道选择，
	// 它会优先于环境变量，导致断言随机器状态漂移。
	originConfigDir := defaultConfigDir
	defaultConfigDir = t.TempDir()
	t.Cleanup(func() { defaultConfigDir = originConfigDir })

	t.Setenv(envChannel, ChannelStable)
	t.Setenv(envToken, ``)
	t.Setenv(envWebHost, srv.URL)
	t.Setenv(envAPIHost, `http://127.0.0.1:1`)
	t.Setenv(envDisabled, ``)
	t.Setenv(envVersion, `5.4.0`)
	t.Setenv(envBuildDate, `2026-11-01T08:00:00Z`)

	original := freeDiskSpaceFn
	defer func() { freeDiskSpaceFn = original }()
	freeDiskSpaceFn = func(string) (int64, error) { return 1 << 30, nil }

	preview := (&Service{}).Preview()

	if !preview.Info.HasUpdate {
		t.Fatalf("5.4.0 应对 v5.5.0 判定有新版本，实际 %+v", preview.Info)
	}
	if strings.Compare(preview.Info.LatestTag, `v5.5.0`) != 0 || strings.Compare(preview.Target.Tag, `v5.5.0`) != 0 {
		t.Fatalf("目标 tag 应为 v5.5.0，实际 info=%q target=%q",
			preview.Info.LatestTag, preview.Target.Tag)
	}
	if preview.Info.LatestPublishedAt == 0 {
		t.Fatal("稳定通道应带回发布标签的发布时间")
	}
	if strings.Compare(preview.Current.Version, `5.4.0`) != 0 || strings.Compare(preview.Current.Tag, `v5.4.0`) != 0 {
		t.Fatalf("当前侧应反映运行版本，实际 %+v", preview.Current)
	}
	if preview.Current.BuildAt == 0 {
		t.Fatal("当前侧应带回构建时间")
	}

	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		// 非 linux：manual 形态没有附件，不能在线升级，也不该估算空间需求
		if preview.CanUpgrade || strings.Compare(preview.Info.Method, MethodManual) != 0 {
			t.Fatalf("非 linux 应走手动更新，实际 method=%q can_upgrade=%v",
				preview.Info.Method, preview.CanUpgrade)
		}
		if preview.Target.PackageSize != 0 || preview.Disk.Required != 0 {
			t.Fatalf("无附件时不应探测体积，实际 %+v", preview.Target)
		}
		return
	}

	if !preview.CanUpgrade {
		t.Fatalf("linux 二进制部署应可在线升级，实际 %+v", preview.Info)
	}
	if preview.Target.PackageSize != packageSize {
		t.Fatalf("升级包体积应为 %d，实际 %d", packageSize, preview.Target.PackageSize)
	}
	if strings.Compare(preview.Disk.Dir, filepath.Dir(ExecutablePath())) != 0 {
		t.Fatalf("落盘目录应为程序所在目录，实际 %q", preview.Disk.Dir)
	}
	if preview.Disk.Required != packageSize+diskSpaceReserve || !preview.Disk.Enough {
		t.Fatalf("空间判定不符，实际 %+v", preview.Disk)
	}
}

// TestParseReleaseCarriesTagAndTime 稳定通道解析结果要带上 tag 原文与发布时间，
// 升级预览靠它们展示「装的是哪个 tag、什么时候发的」
func TestParseReleaseCarriesTagAndTime(t *testing.T) {
	body := `[{"tag_name":"v5.4.1","prerelease":false,"body":"发布说明",
		"updated_at":"2026-11-16T01:02:03Z","created_at":"2026-11-01T00:00:00Z"}]`
	releases, err := parseReleaseBodyForTest([]byte(body), ChannelStable)
	if err != nil {
		t.Fatalf("解析发布列表失败: %v", err)
	}
	if strings.Compare(releases.Tag, `v5.4.1`) != 0 {
		t.Fatalf("tag 原文应为 v5.4.1，实际 %q", releases.Tag)
	}
	wantAt, err := time.Parse(time.RFC3339, `2026-11-16T01:02:03Z`)
	if err != nil {
		t.Fatalf("测试数据时间非法: %v", err)
	}
	if !releases.PublishedAt.Equal(wantAt) {
		t.Fatalf("发布时间应为 Release 更新时间，实际 %s", releases.PublishedAt)
	}
}
