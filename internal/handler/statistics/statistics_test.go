// statistics_test.go 上报接口的限流与分支：429 / 参数错误路径。
//
// 现有 helpers_test.go 覆盖纯函数，server 层的 statistics_site_api_test.go
// 覆盖正常上报链路；这里补齐限流器与 Report 的异常分支。
package statistics

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	statsvc "cnb.cool/liumou178/GoPanel/internal/service/statistics"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newTestDB 建库 + 迁移（Ingest 需要真实 SQLite；与 server 层冒烟同模式）。
func newTestDB(t *testing.T) {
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
}

// newTestEngine 装配真实路由的 gin 引擎（与生产同口径，走 Register）。
func newTestEngine(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	New(statsvc.New()).Register(e.Group(`/api/statistics`))
	return e
}

// postReport 发一次上报请求，返回响应 recorder。
func postReport(t *testing.T, e *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, `/api/statistics/report`, strings.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// TestIPLimiterFixedWindow 固定窗口计数：窗口内放行 limit 次，超出拒绝；IP 互不影响。
func TestIPLimiterFixedWindow(t *testing.T) {
	lim := newIPLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if !lim.allow(`10.0.0.1`) {
			t.Fatalf("窗口内第 %d 次应放行", i+1)
		}
	}
	if lim.allow(`10.0.0.1`) {
		t.Fatal("超过窗口上限应拒绝")
	}
	if !lim.allow(`10.0.0.2`) {
		t.Fatal("另一个 IP 不应受影响")
	}
}

// TestIPLimiterWindowRoll 窗口滚动后重新计数。
// 窗口起点按 Unix 秒截断（见 limitWindow.start），窗口取 1.1s 保证跨秒。
func TestIPLimiterWindowRoll(t *testing.T) {
	lim := newIPLimiter(2, 1100*time.Millisecond)
	if !lim.allow(`10.0.0.1`) || !lim.allow(`10.0.0.1`) {
		t.Fatal("窗口内前两次应放行")
	}
	if lim.allow(`10.0.0.1`) {
		t.Fatal("窗口内第三次应拒绝")
	}
	time.Sleep(1200 * time.Millisecond)
	if !lim.allow(`10.0.0.1`) {
		t.Fatal("窗口滚动后应重新放行")
	}
}

// TestIPLimiterGCCleanExpired gcLocked 清掉过期窗口、保留未过期窗口。
func TestIPLimiterGCCleanExpired(t *testing.T) {
	lim := newIPLimiter(5, time.Minute)
	now := time.Now()
	lim.hits[`10.0.0.1`] = &limitWindow{count: 2, start: now.Add(-2 * time.Minute).Unix()} // 过期
	lim.hits[`10.0.0.2`] = &limitWindow{count: 2, start: now.Unix()}                       // 未过期
	lim.lastGC = now.Add(-2 * time.Minute)                                                 // 距上次 GC 已超过一个窗口
	lim.gcLocked(now)
	if _, ok := lim.hits[`10.0.0.1`]; ok {
		t.Fatal("过期窗口应被清理")
	}
	if _, ok := lim.hits[`10.0.0.2`]; !ok {
		t.Fatal("未过期窗口应保留")
	}
	if !lim.lastGC.Equal(now) {
		t.Fatal("GC 时间戳应推进到本次触发时刻")
	}
	// 窗口内不重复 GC
	lim.gcLocked(now.Add(10 * time.Second))
	if !lim.lastGC.Equal(now) {
		t.Fatal("窗口内不应再次 GC")
	}
}

// TestReportRateLimited 超过单 IP 上限返回 429（拒绝发生在解析参数之前）。
func TestReportRateLimited(t *testing.T) {
	newTestDB(t)
	gin.SetMode(gin.TestMode)
	e := gin.New()
	h := New(statsvc.New())
	h.lim = newIPLimiter(1, time.Minute) // 收紧为 1 次/分钟
	h.Register(e.Group(`/api/statistics`))

	payload := `{"install_id":"rate-0001","version":"1.0.0"}`
	if rec := postReport(t, e, payload); rec.Code != http.StatusOK {
		t.Fatalf("首次上报应成功，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec := postReport(t, e, payload)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("第二次上报应返回 429，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("429 响应应为 JSON: %v", err)
	}
	if body[`message`] != `上报过于频繁，请稍后再试` {
		t.Fatalf("429 文案不符: %+v", body)
	}
}

// TestReportRejectsInvalidJSON 参数解析失败返回 400（带具体原因）。
func TestReportRejectsInvalidJSON(t *testing.T) {
	newTestDB(t)
	e := newTestEngine(t)
	rec := postReport(t, e, `{not-json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应返回 400，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`参数错误`)) {
		t.Fatalf("400 响应应说明参数错误: %s", rec.Body.String())
	}
}
