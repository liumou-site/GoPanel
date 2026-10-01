package upgrade

import (
	"testing"
	"time"
)

// provider meta 纯逻辑：dev 发布元数据解析、构建时间解析与「是否新版」判定。

const devReleaseJSON = `[
  {
    "tag_name": "dev",
    "prerelease": true,
    "created_at": "2026-09-30T04:37:12Z",
    "updated_at": "2026-09-30T04:37:12Z",
    "assets": [
      {"name": "SHA256SUMS", "created_at": "2026-09-30T05:01:50Z", "updated_at": "2026-09-30T07:03:21Z"},
      {"name": "GoPanel-linux-amd64.tar.gz", "created_at": "2026-09-30T05:01:49Z", "updated_at": "2026-09-30T07:19:46Z"}
    ]
  },
  {"tag_name": "v5.4.1", "prerelease": false, "updated_at": "2026-09-29T10:00:00Z"}
]`

func mustDecode(t *testing.T, body string) []apiRelease {
	t.Helper()
	releases, err := decodeReleases([]byte(body))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return releases
}

func TestParseDevReleaseMetaPrefersAssetTime(t *testing.T) {
	// 附件（本机架构升级包）的更新时间优先于 Release 自身的更新时间
	meta := parseDevReleaseMeta(mustDecode(t, devReleaseJSON), "GoPanel-linux-amd64.tar.gz")
	if meta.Tag != "dev" {
		t.Fatalf("应定位 dev 发布，实际 %q", meta.Tag)
	}
	if meta.TimeSource != timeSourceAsset {
		t.Fatalf("时间来源应为 asset，实际 %q", meta.TimeSource)
	}
	want := time.Date(2026, 9, 30, 7, 19, 46, 0, time.UTC)
	if !meta.Time.Equal(want) {
		t.Fatalf("附件时间应为 %v，实际 %v", want, meta.Time)
	}
}

func TestParseDevReleaseMetaFallsBackToReleaseTime(t *testing.T) {
	// 本机架构附件不存在（如架构不匹配）时退到 Release 自身的更新时间
	meta := parseDevReleaseMeta(mustDecode(t, devReleaseJSON), "GoPanel-linux-arm64.tar.gz")
	if meta.TimeSource != timeSourceRelease {
		t.Fatalf("时间来源应为 release，实际 %q", meta.TimeSource)
	}
	want := time.Date(2026, 9, 30, 4, 37, 12, 0, time.UTC)
	if !meta.Time.Equal(want) {
		t.Fatalf("Release 时间应为 %v，实际 %v", want, meta.Time)
	}
}

func TestParseDevReleaseMetaNoDevRelease(t *testing.T) {
	meta := parseDevReleaseMeta(mustDecode(t, `[{"tag_name":"v5.4.1"}]`), "GoPanel-linux-amd64.tar.gz")
	if meta.Tag != "" {
		t.Fatalf("无 dev 发布时 Tag 应为空，实际 %q", meta.Tag)
	}
}

func TestParseDevReleaseMetaMissingTimestamps(t *testing.T) {
	// 附件与 Release 都没有可用时间戳时返回零值时间（调用方提示「无法判断」）
	meta := parseDevReleaseMeta(mustDecode(t, `[{"tag_name":"dev","assets":[{"name":"GoPanel-linux-amd64.tar.gz"}]}]`), "GoPanel-linux-amd64.tar.gz")
	if meta.Tag != "dev" {
		t.Fatalf("应定位 dev 发布，实际 %q", meta.Tag)
	}
	if !meta.Time.IsZero() {
		t.Fatalf("无时间戳时应为零值，实际 %v", meta.Time)
	}
}

func TestBuildDateAt(t *testing.T) {
	cases := []struct {
		raw      string
		want     string
		ok       bool
		dateOnly bool
	}{
		{"2026-09-30T07:19:46Z", "2026-09-30T07:19:46Z", true, false},
		{"2026-09-30", "2026-09-30T00:00:00Z", true, true},
		{"2026-09-30 07:19:46", "2026-09-30T07:19:46Z", true, false},
		{"unknown", "", false, false},
		{"", "", false, false},
	}
	for _, c := range cases {
		stamp, ok := buildDateAt(c.raw)
		if ok != c.ok {
			t.Fatalf("%q 可用性应为 %v，实际 %v", c.raw, c.ok, ok)
		}
		if !c.ok {
			continue
		}
		if stamp.DateOnly != c.dateOnly {
			t.Fatalf("%q 日粒度应为 %v，实际 %v", c.raw, c.dateOnly, stamp.DateOnly)
		}
		want, _ := time.Parse(time.RFC3339, c.want)
		if !stamp.At.Equal(want) {
			t.Fatalf("%q 应解析为 %v，实际 %v", c.raw, want, stamp.At)
		}
	}
}

func TestDevPublishIsNewer(t *testing.T) {
	base := time.Date(2026, 9, 30, 5, 0, 0, 0, time.UTC)
	current := BuildStamp{At: base}
	cases := []struct {
		name      string
		published time.Time
		stamp     BuildStamp
		exact     bool // 发布时间是否同为构建时间（BUILD_DATE 附件）
		want      bool
	}{
		{"秒级：发布方更新", base.Add(time.Hour), current, false, true},
		{"秒级：同一时间", base, current, false, false},
		{"秒级：发布方更早", base.Add(-time.Hour), current, false, false},
		{"秒级：上传偏移窗口内视为同一构建", base.Add(4*time.Minute + 33*time.Second), current, false, false},
		{"秒级：窗口边界（恰为窗口宽）不算新", base.Add(devPublishSkewWindow), current, false, false},
		{"秒级：超出窗口算新", base.Add(devPublishSkewWindow + time.Minute), current, false, true},
		{"精确：同为构建时间，晚 1 秒即新", base.Add(time.Second), current, true, true},
		{"精确：同为构建时间，相等即同一构建", base, current, true, false},
		{"日粒度：同日稍晚不算新", base.Add(2 * time.Hour), BuildStamp{At: base, DateOnly: true}, false, false},
		{"日粒度：次日算新", base.Add(24 * time.Hour), BuildStamp{At: base, DateOnly: true}, false, true},
		{"日粒度：前一日不算新", base.Add(-24 * time.Hour), BuildStamp{At: base, DateOnly: true}, false, false},
	}
	for _, c := range cases {
		if got := devPublishIsNewer(c.published, c.stamp, c.exact); got != c.want {
			t.Fatalf("%s：应为 %v，实际 %v", c.name, c.want, got)
		}
	}
}
