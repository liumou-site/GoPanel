package statistics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestReposEndpoint 仓库收藏 / Fork 接口：返回 CNB 与 GitHub 两条序列与按天趋势。
func TestReposEndpoint(t *testing.T) {
	newTestDB(t)
	e := newTestEngine(t)

	req := httptest.NewRequest(http.MethodGet, `/api/statistics/repos?days=7`, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("返回 %d: %s", rec.Code, rec.Body.String())
	}
	envelope := struct {
		Data []struct {
			Platform  string `json:"platform"`
			Repo      string `json:"repo"`
			RepoURL   string `json:"repo_url"`
			Stars     int    `json:"stars"`
			Forks     int    `json:"forks"`
			Commits   int    `json:"commits"`
			UpdatedAt int64  `json:"updated_at"`
			Trend     []struct {
				Date  string `json:"date"`
				Stars int    `json:"stars"`
				Forks int    `json:"forks"`
			} `json:"trend"`
		} `json:"data"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, rec.Body.String())
	}
	if len(envelope.Data) != 2 {
		t.Fatalf("应返回 CNB 与 GitHub 两条序列，实际 %d", len(envelope.Data))
	}
	seen := map[string]bool{}
	for _, item := range envelope.Data {
		seen[item.Platform] = true
		if strings.Compare(item.Repo, ``) == 0 || strings.Compare(item.RepoURL, ``) == 0 {
			t.Fatalf("仓库标识/主页地址不应为空: %+v", item)
		}
		if item.Commits != 0 {
			t.Fatalf("%s 无快照时提交次数应返回 0，实际 %d", item.Platform, item.Commits)
		}
		if len(item.Trend) != 7 {
			t.Fatalf("%s 趋势应返回 7 个点，实际 %d", item.Platform, len(item.Trend))
		}
	}
	if !seen[`cnb`] || !seen[`github`] {
		t.Fatalf("应包含 cnb 与 github，实际 %+v", seen)
	}

	// 缺省 days → 30
	req = httptest.NewRequest(http.MethodGet, `/api/statistics/repos`, nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("缺省 days 返回 %d: %s", rec.Code, rec.Body.String())
	}
	envelope.Data = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if len(envelope.Data) != 2 || len(envelope.Data[0].Trend) != 30 {
		t.Fatalf("缺省应返回 30 天趋势: %+v", envelope.Data)
	}
}
