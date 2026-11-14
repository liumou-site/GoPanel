// statistics_site_test.go 统计端引擎装配的行为补测：探活与产物缺失降级。
//
// 正常上报/查询链路见 statistics_site_api_test.go；这里覆盖引擎层的两个分支：
// /healthz 探活信封、SPA 产物缺失时「页面 404 但 API 照常」的降级形态。
package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestStatisticsHealthz 探活返回 200 与统计端标识（探针只看 HTTP 200，信封给诊断用）。
func TestStatisticsHealthz(t *testing.T) {
	h := newStatisticsSite(t)
	req := httptest.NewRequest(http.MethodGet, `/healthz`, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz 应返回 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, `"statistics"`) {
		t.Fatalf("/healthz 应包含 service=statistics: %s", body)
	}
}

// TestStatisticsSiteWithoutAssets 产物缺失降级：页面 404、API 照常可用。
func TestStatisticsSiteWithoutAssets(t *testing.T) {
	h := newStatisticsSite(t) // StatisticsSiteOptions{}：FS 与 Dir 双缺

	req := httptest.NewRequest(http.MethodGet, `/`, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("产物缺失时入口页应 404，实际 %d", rec.Code)
	}
	// 深层 SPA 路由同样 404（没有 index 可回退）
	req = httptest.NewRequest(http.MethodGet, `/some/route`, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("产物缺失时深层路由应 404，实际 %d", rec.Code)
	}
	// API 不受影响
	overview := doJSON(t, h, jsonRequest{method: http.MethodGet, path: `/api/statistics/overview`})
	if _, ok := overview[`data`]; !ok {
		t.Fatalf("产物缺失时概览接口应照常返回: %+v", overview)
	}
}
