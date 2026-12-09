// store_repo_tags_cnb_test.go CNB 平台的 tag 取数：SDK 请求路径与响应映射。
package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStoreCNBGitTagsVia 校验 SDK 走的是站点侧 /<slug>/-/git/tags，
// 并把 name / commit.sha / commit.commit.author.date 映射为 StoreRepoTag。
func TestStoreCNBGitTagsVia(t *testing.T) {
	var gotPath, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = w.Write([]byte(`[
			{"name":"v1.9.1","target":"abc123","target_type":"commit",
			 "commit":{"sha":"abc123","commit":{"author":{"date":"2026-11-06T04:27:08+08:00"}}}},
			{"name":"latest","target":"def456","target_type":"commit","commit":{"sha":"def456"}},
			{"name":"","commit":{"sha":"ignored"}}
		]`))
	}))
	defer server.Close()

	tags, err := storeCNBGitTagsVia(server.URL, `owner/repo`, ``)
	if err != nil {
		t.Fatalf("SDK 拉取 tag 失败: %v", err)
	}
	if strings.Compare(gotPath, `/owner/repo/-/git/tags`) != 0 {
		t.Fatalf("请求路径不符: %s", gotPath)
	}
	if strings.Compare(gotQuery, ``) == 0 {
		t.Fatal("应带分页参数请求 tag 列表")
	}
	if len(tags) != 2 {
		t.Fatalf("空名 tag 应被跳过，实际 %d 条: %+v", len(tags), tags)
	}
	if strings.Compare(tags[0].Name, `v1.9.1`) != 0 || strings.Compare(tags[0].SHA, `abc123`) != 0 || strings.Compare(tags[0].Date, `2026-11-06T04:27:08+08:00`) != 0 {
		t.Fatalf("tag 映射不符: %+v", tags[0])
	}
	if strings.Compare(tags[1].Name, `latest`) != 0 || strings.Compare(tags[1].Date, ``) != 0 {
		t.Fatalf("缺提交时间的 tag 应留空: %+v", tags[1])
	}
}

// TestStoreCNBGitTagsViaHTTPError 接口返回非 2xx 时返回错误（由上层决定是否降级）
func TestStoreCNBGitTagsViaHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	if _, err := storeCNBGitTagsVia(server.URL, `owner/repo`, ``); err == nil {
		t.Fatal("接口返回 404 时应报错")
	}
}

// TestStoreCNBClientInvalidBase 基址非法时构造失败
func TestStoreCNBClientInvalidBase(t *testing.T) {
	if _, err := storeCNBClient("://bad", ``); err == nil {
		t.Fatal("非法基址应报错")
	}
}

// TestNewStoreRepoTagsResult 结果构造统一收口：排序 + 截断 + 空列表归一
func TestNewStoreRepoTagsResult(t *testing.T) {
	result := newStoreRepoTagsResult(`https://cnb.cool/owner/repo`, `cnb`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `latest`}, {Name: `v1.0.0`}, {Name: `v1.2.0`}})
	if strings.Compare(result.Source, storeTagSourceRegistry) != 0 || strings.Compare(result.Platform, `cnb`) != 0 {
		t.Fatalf("来源 / 平台不符: %+v", result)
	}
	if strings.Compare(result.Tags[0].Name, `v1.2.0`) != 0 {
		t.Fatalf("版本形 tag 应排在流动标签之前: %+v", result.Tags)
	}
	if empty := newStoreRepoTagsResult(``, `cnb`, storeTagSourceGit, nil); empty.Tags == nil {
		t.Fatal("空列表应归一为空切片（前端按数组消费）")
	}
}
