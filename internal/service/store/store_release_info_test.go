// store_release_info_test.go 发布元信息取数的单测：REST 响应解析、404 降级、
// 失败负缓存与发布说明截断。
package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

func TestParseStoreReleaseTime(t *testing.T) {
	stamp := `2026-11-16T10:30:00Z`
	got := parseStoreReleaseTime(``, stamp)
	if got.IsZero() || strings.Compare(got.Format(time.RFC3339), stamp) != 0 {
		t.Fatalf(`时间解析不符: %v`, got)
	}
	if !parseStoreReleaseTime(`not-a-time`, ``).IsZero() {
		t.Fatalf(`非法时间应返回零值`)
	}
}

func TestTruncateStoreReleaseNotes(t *testing.T) {
	short := `  修复若干问题  `
	if got := truncateStoreReleaseNotes(short); strings.Compare(got, `修复若干问题`) != 0 {
		t.Fatalf(`短说明应仅去空白: %q`, got)
	}
	long := strings.Repeat(`修复`, storeReleaseNotesMaxLen)
	got := truncateStoreReleaseNotes(long)
	if len(got) > storeReleaseNotesMaxLen+100 {
		t.Fatalf(`超长说明未截断: %d 字节`, len(got))
	}
	if !strings.HasSuffix(got, `（发布说明过长，已截断）`) {
		t.Fatalf(`截断提示缺失: %q`, got[maxInt(0, len(got)-40):])
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func TestFetchStoreRESTReleaseMeta(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantFound  bool
		wantPrerel bool
		wantNotes  string
	}{
		{
			name:      `正式发布`,
			status:    http.StatusOK,
			body:      `{"tag_name":"v0.4.2","body":"### 修复\n- 内存泄漏","prerelease":false,"published_at":"2026-11-16T10:30:00Z","html_url":"https://example.com/r/v0.4.2"}`,
			wantFound: true, wantNotes: "### 修复\n- 内存泄漏",
		},
		{
			name:       `预发布`,
			status:     http.StatusOK,
			body:       `{"tag_name":"v0.5.0-beta.1","body":"beta","prerelease":true,"created_at":"2026-11-15T00:00:00Z"}`,
			wantFound:  true,
			wantPrerel: true,
			wantNotes:  `beta`,
		},
		{name: `无 Release`, status: http.StatusNotFound, body: `{"message":"Not Found"}`},
		{name: `草稿不算发布`, status: http.StatusOK, body: `{"tag_name":"v9.9.9","draft":true}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer server.Close()
			meta, err := fetchStoreRESTReleaseMeta(storeReleaseRESTQuery{
				Tag: `v0.4.2`, APIURL: server.URL, PageURL: `https://example.com/releases/v0.4.2`,
			})
			if err != nil {
				t.Fatalf(`不应报错: %v`, err)
			}
			if meta.Found != c.wantFound || meta.Prerelease != c.wantPrerel || strings.Compare(meta.Notes, c.wantNotes) != 0 {
				t.Fatalf(`结果不符: %+v`, meta)
			}
			if strings.Compare(meta.URL, ``) == 0 {
				t.Fatalf(`发布页地址不应为空`)
			}
		})
	}
}

func TestStoreAppReleaseMetaCachesFailure(t *testing.T) {
	calls := 0
	old := storeReleaseMetaFetcher
	storeReleaseMetaFetcher = func(*storeRepoTarget, string) (*storeReleaseMeta, error) {
		calls++
		return nil, fmt.Errorf(`平台不可用`)
	}
	t.Cleanup(func() { storeReleaseMetaFetcher = old })

	app := &storedata.App{Repository: `https://github.com/example/demo`}
	if _, err := storeAppReleaseMeta(app, `v0.4.2`); err == nil {
		t.Fatalf(`取数失败应返回错误`)
	}
	if _, err := storeAppReleaseMeta(app, `v0.4.2`); err == nil {
		t.Fatalf(`负缓存期间仍应返回错误`)
	}
	if calls != 1 {
		t.Fatalf(`失败结果应命中负缓存，实际请求 %d 次`, calls)
	}
}
