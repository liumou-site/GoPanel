// upstream_node_transfer_api_test.go 后端节点导入导出的端到端闭环：
// 导出 CSV（不含自动检测列）→ 原样回灌（同名覆盖）→ 新增行导入成功 →
// 改名/新增混合回灌 → 坏行只记失败明细（附行号）。
package server_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
	"cnb.cool/liumou178/GoPanel/internal/server"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	settings "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// nodeImportStat 导入统计（与 upstream.ImportResult 字段对齐）。
type nodeImportStat struct {
	Total   int `json:"total"`
	Created int `json:"created"`
	Skipped int `json:"skipped"`
	Updated int `json:"updated"`
	Failed  []struct {
		Row    int    `json:"row"`
		Reason string `json:"reason"`
	} `json:"failed"`
}

func TestUpstreamNodeTransferAPI(t *testing.T) {
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "node-transfer.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(operationlog.Reset)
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
	if err := user.New().CreateFounder("admin", "admin123"); err != nil {
		t.Fatalf("创建创始人失败: %v", err)
	}
	s := server.New(&config.Config{Server: config.Server{Port: 0}, DB: config.DB{Type: "sqlite"}, Sys: config.Sys{Env: "test"}})
	cookie := proxyLogin(t, s.Engine)

	// 准备两个节点
	for _, body := range []string{
		`{"name":"t-node-1","address":"10.0.0.1","port":8080,"remark":"r1"}`,
		`{"name":"t-node-2","address":"10.0.0.2","port":8081}`,
	} {
		if rec := nodeTransferRequest(&nodeTransferRequestParams{t: t, engine: s.Engine, cookie: cookie, method: http.MethodPost, path: "/api/upstream/nodes", body: []byte(body), contentType: "application/json"}); rec.Code != http.StatusOK {
			t.Fatalf("创建节点应 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 导出：应为 CSV 附件（BOM + 表头 + 2 行数据）
	rec := nodeTransferRequest(&nodeTransferRequestParams{t: t, engine: s.Engine, cookie: cookie, method: http.MethodGet, path: "/api/upstream/nodes/export"})
	if rec.Code != http.StatusOK {
		t.Fatalf("导出应 200，实际 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("导出 Content-Type 应为 text/csv，实际 %q", ct)
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("导出 CSV 应带 UTF-8 BOM（Excel 识别中文表头）")
	}
	records, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF}))).ReadAll()
	if err != nil {
		t.Fatalf("导出内容不是合法 CSV: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("导出应含表头 + 2 行，实际 %d 行: %v", len(records), records)
	}
	if strings.Compare(records[0][0], "节点名称") != 0 || strings.Compare(records[0][1], "节点协议") != 0 || len(records[0]) != 7 {
		t.Fatalf("导出表头异常: %v", records[0])
	}
	// 表头不得出现自动检测/派生列（在线状态、绑定上游数、最近检测时间等）
	for _, h := range records[0] {
		if strings.Contains(h, "在线") || strings.Contains(h, "绑定") || strings.Contains(h, "检测") {
			t.Fatalf("导出表头不应含自动检测列 %q: %v", h, records[0])
		}
	}

	// 原样回灌：两行同名 → 全部覆盖更新，不新增
	result := importNodes(t, s.Engine, cookie, mustCSV(t, records))
	if result.Total != 2 || result.Created != 0 || result.Updated != 2 || len(result.Failed) != 0 {
		t.Fatalf("原样回灌应全部覆盖更新，实际 %+v", result)
	}
	// 回灌把第一行改成新地址：确认覆盖真的落库（不是跳过）
	edited := [][]string{records[0], {"t-node-1", "https", "10.0.0.9", "9090", "disabled", "改过", ""}}
	result = importNodes(t, s.Engine, cookie, mustCSV(t, edited))
	if result.Total != 1 || result.Updated != 1 || len(result.Failed) != 0 {
		t.Fatalf("改名回灌应 1 行覆盖更新，实际 %+v", result)
	}
	if rec := nodeTransferRequest(&nodeTransferRequestParams{t: t, engine: s.Engine, cookie: cookie, method: http.MethodGet, path: "/api/upstream/nodes?like_name=t-node-1"}); !strings.Contains(rec.Body.String(), `10.0.0.9`) {
		t.Fatalf("覆盖更新未落库: %s", rec.Body.String())
	}

	// 新增一行 + 一行坏数据（端口越界）：成功 1、失败 1（指向 CSV 第 3 行）
	rows := [][]string{
		records[0],
		{"t-node-3", "http", "10.0.0.3", "8082", "disabled", "导入新增", ""},
		{"t-node-4", "http", "10.0.0.4", "70000", "enabled", "", ""},
	}
	result = importNodes(t, s.Engine, cookie, mustCSV(t, rows))
	if result.Total != 2 || result.Created != 1 || result.Skipped != 0 || len(result.Failed) != 1 {
		t.Fatalf("导入统计异常: %+v", result)
	}
	if result.Failed[0].Row != 3 || !strings.Contains(result.Failed[0].Reason, "端口超出范围") {
		t.Fatalf("失败明细应指向第 3 行端口越界，实际 %+v", result.Failed[0])
	}

	// 模板下载可用
	if rec := nodeTransferRequest(&nodeTransferRequestParams{t: t, engine: s.Engine, cookie: cookie, method: http.MethodGet, path: "/api/upstream/nodes/import_template"}); rec.Code != http.StatusOK {
		t.Fatalf("模板下载应 200，实际 %d", rec.Code)
	}

	// 最终节点数 = 原有 2 + 新增 1
	rec = nodeTransferRequest(&nodeTransferRequestParams{t: t, engine: s.Engine, cookie: cookie, method: http.MethodGet, path: "/api/upstream/nodes?page=1&size=10"})
	var listed struct {
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if listed.Data.Total != 3 {
		t.Fatalf("节点总数应 3，实际 %d", listed.Data.Total)
	}
}

// nodeTransferRequestParams nodeTransferRequest 入参。
type nodeTransferRequestParams struct {
	t           *testing.T  // 测试实例
	engine      *gin.Engine // 被测路由引擎
	cookie      string      // 登录会话 Cookie
	method      string      // 请求方法
	path        string      // 请求路径（含查询串）
	body        []byte      // 请求体（nil 表示无）
	contentType string      // Content-Type（空表示不设置）
}

// nodeTransferRequest 带会话 cookie 发起请求（contentType 为空则不设置）。
func nodeTransferRequest(p *nodeTransferRequestParams) *httptest.ResponseRecorder {
	p.t.Helper()
	req := httptest.NewRequest(p.method, p.path, bytes.NewReader(p.body))
	if strings.Compare(p.contentType, ``) != 0 {
		req.Header.Set("Content-Type", p.contentType)
	}
	req.Header.Set("Cookie", p.cookie)
	rec := httptest.NewRecorder()
	p.engine.ServeHTTP(rec, req)
	return rec
}

// importNodes 以 multipart 上传 CSV 并解析导入统计。
func importNodes(t *testing.T, engine *gin.Engine, cookie, content string) nodeImportStat {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "nodes.csv")
	if err != nil {
		t.Fatalf("构造上传表单失败: %v", err)
	}
	if _, err = part.Write([]byte(content)); err != nil {
		t.Fatalf("写入上传内容失败: %v", err)
	}
	if err = writer.Close(); err != nil {
		t.Fatalf("关闭上传表单失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/upstream/nodes/import", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("导入应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data nodeImportStat `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析导入结果失败: %v (%s)", err, rec.Body.String())
	}
	return out.Data
}

// mustCSV 把行集序列化为 CSV 文本。
func mustCSV(t *testing.T, rows [][]string) string {
	t.Helper()
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.WriteAll(rows); err != nil {
		t.Fatalf("序列化 CSV 失败: %v", err)
	}
	writer.Flush()
	return buf.String()
}
