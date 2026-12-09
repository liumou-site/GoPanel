package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestBodyLimitRejectsOversizedJSON 超过上限的 JSON 请求体应被拒绝（绑定失败）。
func TestBodyLimitRejectsOversizedJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(BodyLimit(128, 1024))
	e.POST(`/json`, func(c *gin.Context) {
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})

	payload := `{"data":"` + strings.Repeat(`a`, 4096) + `"}`
	req := httptest.NewRequest(http.MethodPost, `/json`, strings.NewReader(payload))
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf(`超大请求体应被拒绝，实际 %d`, rec.Code)
	}
}

// TestBodyLimitAllowsSmallJSON 未超限的请求正常放行。
func TestBodyLimitAllowsSmallJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(BodyLimit(1<<20, 1<<20))
	e.POST(`/json`, func(c *gin.Context) {
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, `/json`, strings.NewReader(`{"ok":true}`))
	req.Header.Set(`Content-Type`, `application/json`)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(`正常请求应放行，实际 %d`, rec.Code)
	}
}

// TestBodyLimitMultipartUsesLargeQuota multipart 走上限更大的那一档。
func TestBodyLimitMultipartUsesLargeQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(BodyLimit(16, 1<<20))
	e.POST(`/upload`, func(c *gin.Context) {
		if _, err := c.FormFile(`file`); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusOK)
	})

	body := &strings.Builder{}
	body.WriteString("--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.bin\"\r\n\r\n")
	body.WriteString(strings.Repeat(`x`, 4096))
	body.WriteString("\r\n--b--\r\n")
	req := httptest.NewRequest(http.MethodPost, `/upload`, strings.NewReader(body.String()))
	req.Header.Set(`Content-Type`, `multipart/form-data; boundary=b`)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(`multipart 应使用大档上限，实际 %d`, rec.Code)
	}
}
