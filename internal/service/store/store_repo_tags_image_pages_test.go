// store_repo_tags_image_pages_test.go tags/list 分页取全量 + 同核心版本排序回归。
//
// 回归背景（2026-11-24 用户实测）：单页 n=100 只拿到字典序最前的一段，最新
// 版本排在后面几页，导致「最新 3 个」显示成老版本。这里锁定两点：按 Link
// rel="next" 累积全量后再截断；同一核心版本的纯版本号排在变体前面。
package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStoreImageV2ListTagsFollowsPagination 第一页带 Link rel="next" 时继续取
// 第二页，累积后再按商店设置截断（这里 limit=10，两页各 3 个全部保留）。
func TestStoreImageV2ListTagsFollowsPagination(t *testing.T) {
	originalLimit := storeVersionTagLimit
	t.Cleanup(func() { storeVersionTagLimit = originalLimit })
	storeVersionTagLimit = func() int { return 10 }

	var pages int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.URL.Path, `/v2/library/nginx/tags/list`) != 0 {
			t.Errorf("意外请求路径: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		pages++
		w.Header().Set(`Content-Type`, `application/json`)
		if strings.Compare(r.URL.Query().Get(`last`), ``) == 0 {
			// 首页：给出下一页（相对地址，客户端要补成绝对地址）
			w.Header().Set(`Link`, fmt.Sprintf(`</v2/library/nginx/tags/list?last=1.30.1&n=%d>; rel="next"`, storeImageV2PageSize))
			_, _ = w.Write([]byte(`{"name":"library/nginx","tags":["1.13","1.12","1.30.1"]}`))
			return
		}
		// 第二页：无 Link，分页结束
		_, _ = w.Write([]byte(`{"name":"library/nginx","tags":["1.30.0","1.29.9","1.29.8"]}`))
	}))
	defer server.Close()

	result, err := fetchStoreImageV2TagsFrom(server.URL, `docker.io`, `library/nginx`)
	if err != nil {
		t.Fatalf("分页取数失败: %v", err)
	}
	if pages != 2 {
		t.Fatalf("应跟随 Link 取两页，实际 %d 页", pages)
	}
	if len(result.Tags) != 6 {
		t.Fatalf("应累积两页共 6 个 tag，实际 %d：%+v", len(result.Tags), result.Tags)
	}
	// 最新版本排首位（不再被首页字典序最前的 1.13 顶替）
	if strings.Compare(result.Tags[0].Name, `1.30.1`) != 0 {
		t.Fatalf("最新 tag 应为 1.30.1，实际 %+v", result.Tags)
	}
}

// TestStoreImageV2NextLink 解析 Link 头：只认 rel="next"，同头带 prev 时也能
// 正确挑出下一页地址；没有分页信息时返回空串。
func TestStoreImageV2NextLink(t *testing.T) {
	link := `</v2/library/nginx/tags/list?last=1.30.1&n=1000>; rel="next", </v2/library/nginx/tags/list?last=1&n=1000>; rel="prev"`
	if got := storeImageV2NextLink(link); strings.Compare(got, `/v2/library/nginx/tags/list?last=1.30.1&n=1000`) != 0 {
		t.Fatalf("应取 rel=next 的地址，实际 %q", got)
	}
	if got := storeImageV2NextURL(`https://docker.1ms.run`, link); strings.Compare(got, `https://docker.1ms.run/v2/library/nginx/tags/list?last=1.30.1&n=1000`) != 0 {
		t.Fatalf("相对地址应补成绝对地址，实际 %q", got)
	}
	if got := storeImageV2NextLink(`</v2/x>; rel="prev"`); strings.Compare(got, ``) != 0 {
		t.Fatalf("没有 next 应返回空串，实际 %q", got)
	}
}

// TestSortStoreTagsPrefersPlainVersion 同一核心版本的多个变体里，纯版本号排
// 在最前：安装向导默认选中首位，用户要装的是 1.30.1 而不是 1.30.1-otel。
func TestSortStoreTagsPrefersPlainVersion(t *testing.T) {
	tags := []StoreRepoTag{
		{Name: `1.30.1-otel`},
		{Name: `1.30.1-alpine`},
		{Name: `1.30.1`},
		{Name: `1.29.9`},
		{Name: `latest`},
	}
	sortStoreTags(tags)
	want := []string{`1.30.1`, `1.30.1-alpine`, `1.30.1-otel`, `1.29.9`, `latest`}
	for i, name := range want {
		if strings.Compare(tags[i].Name, name) != 0 {
			t.Fatalf("位置 %d 应为 %s，实际 %s（全部: %v）", i, name, tags[i].Name, tags)
		}
	}
}
