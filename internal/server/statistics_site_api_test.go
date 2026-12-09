// statistics_site_api_test.go 统计端接口冒烟：上报幂等 + 公共查询无需登录。
package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newStatisticsSite 建库 + 迁移，返回统计端引擎。
func newStatisticsSite(t *testing.T) http.Handler {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "stat.db")})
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
	return NewStatisticsSite(StatisticsSiteOptions{})
}

// jsonRequest 一次 JSON 请求的参数（方法 / 路径 / 请求体）。
//
// 单独成结构体而非平铺成 5 个参数：参数个数检查（最多 4 个）会拦，
// 而这里的三个字段本就属于「同一次请求」，收在一起读起来也更顺。
type jsonRequest struct {
	method string
	path   string
	body   any
}

// doJSON 发一次 JSON 请求并解包信封。
func doJSON(t *testing.T, h http.Handler, r jsonRequest) map[string]any {
	t.Helper()
	var reader *bytes.Reader
	if r.body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(r.body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(r.method, r.path, reader)
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s 返回 %d: %s", r.method, r.path, rec.Code, rec.Body.String())
	}
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, rec.Body.String())
	}
	return out
}

// TestStatisticsReportAndQuery 上报后公共查询能读到聚合结果，且全程无需登录。
func TestStatisticsReportAndQuery(t *testing.T) {
	h := newStatisticsSite(t)
	payload := map[string]any{
		"install_id": "site-test-0001",
		"version":    "1.2.3",
		"channel":    "stable",
		"os":         "linux",
		"arch":       "amd64",
		"apps": []map[string]any{
			{"ident": "redis", "name": "Redis", "version": "7.2"},
		},
	}
	doJSON(t, h, jsonRequest{method: http.MethodPost, path: `/api/statistics/report`, body: payload})
	// 同版本再报一次：安装次数不应翻倍（幂等由统计端判定）
	doJSON(t, h, jsonRequest{method: http.MethodPost, path: `/api/statistics/report`, body: payload})

	overview := doJSON(t, h, jsonRequest{method: http.MethodGet, path: `/api/statistics/overview`})
	data, ok := overview[`data`].(map[string]any)
	if !ok {
		t.Fatalf("概览响应缺少 data: %+v", overview)
	}
	if installs := data[`total_installs`].(float64); installs != 1 {
		t.Fatalf("安装次数应为 1，实际 %v", installs)
	}
	apps := doJSON(t, h, jsonRequest{method: http.MethodGet, path: `/api/statistics/apps?page=1&page_size=10`})
	appsData, ok := apps[`data`].(map[string]any)
	if !ok {
		t.Fatalf("应用排行应为分页对象: %+v", apps[`data`])
	}
	appsList, ok := appsData[`list`].([]any)
	if !ok || len(appsList) != 1 || appsData[`total`].(float64) != 1 {
		t.Fatalf("应用排行应有一条（total=1）: %+v", appsData)
	}
	counts := doJSON(t, h, jsonRequest{method: http.MethodGet, path: `/api/statistics/apps/counts?idents=redis,MySQL`})
	countMap, ok := counts[`data`].(map[string]any)
	if !ok || countMap[`redis`].(float64) != 1 {
		t.Fatalf("批量计数不对: %+v", counts[`data`])
	}
	versions := doJSON(t, h, jsonRequest{method: http.MethodGet, path: `/api/statistics/versions`})
	versionsData, ok := versions[`data`].(map[string]any)
	if !ok {
		t.Fatalf("版本分布应为分页对象: %+v", versions[`data`])
	}
	if list, ok := versionsData[`list`].([]any); !ok || len(list) == 0 {
		t.Fatalf("版本分布应有数据: %+v", versionsData)
	}
	trend := doJSON(t, h, jsonRequest{method: http.MethodGet, path: `/api/statistics/trend?days=7`})
	if list, ok := trend[`data`].([]any); !ok || len(list) != 7 {
		t.Fatalf("趋势应返回 7 个点: %+v", trend[`data`])
	}
}

// TestStatisticsReportRejectsMissingInstallID 缺少安装 ID 的请求被拒（400）。
func TestStatisticsReportRejectsMissingInstallID(t *testing.T) {
	h := newStatisticsSite(t)
	raw, _ := json.Marshal(map[string]any{"version": "1.0.0"})
	req := httptest.NewRequest(http.MethodPost, `/api/statistics/report`, bytes.NewReader(raw))
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺少安装 ID 应返回 400，实际 %d: %s", rec.Code, rec.Body.String())
	}
}
