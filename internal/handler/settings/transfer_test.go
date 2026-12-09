// transfer_test.go 系统配置导入导出的 HTTP 层：路由注册、导出附件、预览与导入。
package settings

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/config"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

var (
	hdbOnce sync.Once
	hdbErr  error
)

// newTransferEngine 起一个带登录态（CtxUserID）的测试引擎，库只准备一次。
func newTransferEngine(t *testing.T) *gin.Engine {
	t.Helper()
	hdbOnce.Do(func() {
		// 库放在不会被 t.TempDir 回收的目录：整包共用一个库，首个用例结束就删掉
		// 会让后续用例写入报「readonly database」
		dir, err := os.MkdirTemp(``, `gopanel-handler-transfer-`)
		if err != nil {
			hdbErr = err
			return
		}
		dbPath := filepath.ToSlash(filepath.Join(dir, `handler-transfer.db`))
		db, err := store.Open(config.DB{Type: `sqlite`, Database: dbPath})
		if err != nil {
			hdbErr = err
			return
		}
		store.SetDefault(db)
		hdbErr = store.Migrate(db)
	})
	if hdbErr != nil {
		t.Fatalf("准备测试库失败: %v", hdbErr)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	h := New()
	h.Register(engine.Group(`/api/manager/settings`))
	return engine
}

// transferMultipart 组装 multipart 上传请求（可带 keys 表单字段）。
func transferMultipart(t *testing.T, raw []byte, keys string) (*bytes.Buffer, string) {
	t.Helper()
	buf := &bytes.Buffer{}
	writer := multipart.NewWriter(buf)
	part, err := writer.CreateFormFile(`file`, `gopanel-settings-test.json`)
	if err != nil {
		t.Fatalf("构造上传表单失败: %v", err)
	}
	if _, err := part.Write(raw); err != nil {
		t.Fatalf("写入上传内容失败: %v", err)
	}
	if strings.Compare(keys, ``) != 0 {
		if err := writer.WriteField(`keys`, keys); err != nil {
			t.Fatalf("写入 keys 字段失败: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("关闭上传表单失败: %v", err)
	}
	return buf, writer.FormDataContentType()
}

// exportDoc 取一份真实导出的配置包并改掉访问地址（只动安全项，避免改动系统 DNS）。
func exportDoc(t *testing.T, engine *gin.Engine) *settingsdata.TransferDoc {
	t.Helper()
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, `/api/manager/settings/transfer/export`, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("导出应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	doc := &settingsdata.TransferDoc{}
	if err := json.Unmarshal(rec.Body.Bytes(), doc); err != nil {
		t.Fatalf("导出内容不是合法 JSON: %v", err)
	}
	return doc
}

// TestTransferExportRoute 导出：附件头 + 配置包结构。
func TestTransferExportRoute(t *testing.T) {
	engine := newTransferEngine(t)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, `/api/manager/settings/transfer/export`, nil))
	if rec.Code == http.StatusNotFound {
		t.Fatal(`GET transfer/export 未注册（404）`)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("导出应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if disposition := rec.Header().Get(`Content-Disposition`); !strings.Contains(disposition, `attachment`) ||
		!strings.Contains(disposition, settingsdata.TransferFileNamePrefix) {
		t.Fatalf("导出应作为附件下载，实际 %q", disposition)
	}
	doc := exportDoc(t, engine)
	if strings.Compare(doc.Kind, settingsdata.TransferKind) != 0 || doc.Settings.Access == nil {
		t.Fatalf("导出包结构不符: %+v", doc)
	}
}

// TestTransferPreviewAndImportRoutes 预览 → 只应用访问地址（不触碰系统 DNS）。
func TestTransferPreviewAndImportRoutes(t *testing.T) {
	engine := newTransferEngine(t)
	doc := exportDoc(t, engine)
	doc.Settings.Access = &settingsdata.TransferAccess{Address: `https://transfer.example.com`}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化配置包失败: %v", err)
	}

	// 预览：访问地址判定为 update，DNS 不会被应用（预览只读）
	body, contentType := transferMultipart(t, raw, ``)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/settings/transfer/preview`, body)
	req.Header.Set(`Content-Type`, contentType)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("预览应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var plan struct {
		Data settingsdata.TransferPlan `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatalf("预览响应解析失败: %v", err)
	}
	var accessItem *settingsdata.TransferItem
	for i := range plan.Data.Items {
		if strings.Compare(plan.Data.Items[i].Key, settingsdata.TransferKeyAccess) == 0 {
			accessItem = &plan.Data.Items[i]
		}
	}
	if accessItem == nil || strings.Compare(accessItem.Action, settingsdata.TransferActionUpdate) != 0 {
		t.Fatalf("访问地址应判定为可导入: %+v", plan.Data.Items)
	}
	if strings.Compare(plan.Data.Kind, settingsdata.TransferKind) != 0 || len(plan.Data.Excluded) == 0 {
		t.Fatalf("预览应回显包标识与「不导出项」: %+v", plan.Data)
	}

	// 导入：只应用访问地址
	body, contentType = transferMultipart(t, raw, settingsdata.TransferKeyAccess)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, `/api/manager/settings/transfer/import`, body)
	req.Header.Set(`Content-Type`, contentType)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("导入应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Data settingsdata.TransferResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("导入响应解析失败: %v", err)
	}
	if len(result.Data.Applied) != 1 || strings.Compare(result.Data.Applied[0], settingsdata.TransferKeyAccess) != 0 {
		t.Fatalf("应只应用访问地址: %+v", result.Data)
	}
	if got := settingssvc.AccessGet().Address; strings.Compare(got, `https://transfer.example.com`) != 0 {
		t.Fatalf("访问地址未生效: %q", got)
	}
}

// TestTransferImportRejectsBadDoc 非法包走 400，而不是 500 或静默成功。
func TestTransferImportRejectsBadDoc(t *testing.T) {
	engine := newTransferEngine(t)
	cases := []struct {
		name string
		raw  []byte
	}{
		{`非法 JSON`, []byte(`{`)},
		{`别人的包`, []byte(`{"kind":"other","version":1}`)},
	}
	for _, tc := range cases {
		body, contentType := transferMultipart(t, tc.raw, ``)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, `/api/manager/settings/transfer/import`, body)
		req.Header.Set(`Content-Type`, contentType)
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: 应 400，实际 %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 未上传文件时同样 400（不是 500）
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, `/api/manager/settings/transfer/preview`, strings.NewReader(``))
	req.Header.Set(`Content-Type`, `multipart/form-data; boundary=none`)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺少文件应 400，实际 %d: %s", rec.Code, rec.Body.String())
	}
}
