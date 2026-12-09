package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/requestid"
)

func testContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/test", nil)
	c.Request.Header.Set("User-Agent", "response-test")
	return c, w
}

// decodeBody 把响应体还原成标准信封，顺带校验 code 与 HTTP status 一致。
func decodeBody(t *testing.T, w *httptest.ResponseRecorder, wantStatus int) Body {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("HTTP status = %d，期望 %d（响应体：%s）", w.Code, wantStatus, w.Body.String())
	}
	var body Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应体不是合法 JSON: %v（内容：%s）", err, w.Body.String())
	}
	if body.Code != wantStatus {
		t.Fatalf("信封 code = %d，期望与 HTTP status 一致 %d", body.Code, wantStatus)
	}
	return body
}

func TestOK(t *testing.T) {
	c, w := testContext(t)
	before := time.Now().UnixMilli()

	OK(c, map[string]int{"count": 3})

	body := decodeBody(t, w, http.StatusOK)
	if strings.Compare(body.Message, "ok") != 0 {
		t.Fatalf("message = %q，期望 ok", body.Message)
	}
	if body.Timestamp < before || body.Timestamp > time.Now().UnixMilli() {
		t.Fatalf("timestamp = %d，不在本次调用时间窗内", body.Timestamp)
	}
	var data map[string]int
	if err := json.Unmarshal(w.Body.Bytes(), &struct{ Data *map[string]int }{Data: &data}); err != nil {
		t.Fatalf("解析 data 失败: %v", err)
	}
	if data["count"] != 3 {
		t.Fatalf("data.count = %d，期望 3", data["count"])
	}
}

func TestErrorEnvelopeCarriesRequestID(t *testing.T) {
	c, w := testContext(t)
	c.Set(requestid.RequestIDContextKey, "trace-42")

	BadRequest(c, "参数错误")

	body := decodeBody(t, w, http.StatusBadRequest)
	if strings.Compare(body.Message, "参数错误") != 0 {
		t.Fatalf("message = %q，期望 参数错误", body.Message)
	}
	if strings.Compare(body.RequestID, "trace-42") != 0 {
		t.Fatalf("request_id = %q，期望从上下文取到 trace-42", body.RequestID)
	}
}

func TestErrorStatusMapping(t *testing.T) {
	cases := []struct {
		name   string
		status int
		call   func(*gin.Context)
	}{
		{"notfound", http.StatusNotFound, func(c *gin.Context) { NotFound(c, "不存在") }},
		{"conflict", http.StatusConflict, func(c *gin.Context) { Conflict(c, "冲突") }},
		{"server", http.StatusInternalServerError, func(c *gin.Context) { ServerError(c, "内部错误") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, w := testContext(t)
			tc.call(c)
			decodeBody(t, w, tc.status)
		})
	}
}

func TestList(t *testing.T) {
	c, w := testContext(t)

	List(c, &ListParams{List: []string{"a", "b"}, Total: 7, Page: 2, Size: 2})

	decodeBody(t, w, http.StatusOK)
	var envelope struct {
		Data ListData `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("解析列表信封失败: %v", err)
	}
	got := envelope.Data
	if got.Total != 7 || got.Page != 2 || got.Size != 2 {
		t.Fatalf("分页元数据 = %+v，期望 total=7 page=2 size=2", got)
	}
	list, ok := got.List.([]interface{})
	if !ok || len(list) != 2 || list[0] != "a" || list[1] != "b" {
		t.Fatalf("list = %v，期望 [a b]", got.List)
	}
}

func TestGinErrorDetail(t *testing.T) {
	c, _ := testContext(t)
	if got := ginErrorDetail(c); strings.Compare(got, "") != 0 {
		t.Fatalf("无错误链时应返回空串，实际 %q", got)
	}
	_ = c.Error(errors.New("第一层"))
	_ = c.Error(errors.New("最深根因"))
	if got := ginErrorDetail(c); strings.Compare(got, "最深根因") != 0 {
		t.Fatalf("应取错误链最后一条，实际 %q", got)
	}
	if got := ginErrorDetail(nil); strings.Compare(got, "") != 0 {
		t.Fatalf("nil context 应返回空串，实际 %q", got)
	}
}
