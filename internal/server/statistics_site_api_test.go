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
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return NewStatisticsSite(StatisticsSiteOptions{})
}

// doJSON 发一次 JSON 请求并解包信封。
func doJSON(t *testing.T, h http.Handler, method, path string, body any) map[string]any {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s 返回 %d: %s", method, path, rec.Code, rec.Body.String())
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
	doJSON(t, h, http.MethodPost, `/api/statistics/report`, payload)
	// 同版本再报一次：安装次数不应翻倍（幂等由统计端判定）
	doJSON(t, h, http.MethodPost, `/api/statistics/report`, payload)

	overview := doJSON(t, h, http.MethodGet, `/api/statistics/overview`, nil)
	data, ok := overview[`data`].(map[string]any)
	if !ok {
		t.Fatalf("概览响应缺少 data: %+v", overview)
	}
	if installs := data[`total_installs`].(float64); installs != 1 {
		t.Fatalf("安装次数应为 1，实际 %v", installs)
	}
	apps := doJSON(t, h, http.MethodGet, `/api/statistics/apps?limit=5`, nil)
	list, ok := apps[`data`].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("应用排行应有一条，实际 %+v", apps[`data`])
	}
	counts := doJSON(t, h, http.MethodGet, `/api/statistics/apps/counts?idents=redis,MySQL`, nil)
	countMap, ok := counts[`data`].(map[string]any)
	if !ok || countMap[`redis`].(float64) != 1 {
		t.Fatalf("批量计数不对: %+v", counts[`data`])
	}
	versions := doJSON(t, h, http.MethodGet, `/api/statistics/versions`, nil)
	if list, ok := versions[`data`].([]any); !ok || len(list) == 0 {
		t.Fatalf("版本分布应有数据: %+v", versions[`data`])
	}
	trend := doJSON(t, h, http.MethodGet, `/api/statistics/trend?days=7`, nil)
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
