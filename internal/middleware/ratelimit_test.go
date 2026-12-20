package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestKeyLimiterAllowAndReset(t *testing.T) {
	l := NewKeyLimiter(2, time.Minute)
	if !l.Allow(`a`) || !l.Allow(`a`) {
		t.Fatal(`前两次应放行`)
	}
	if l.Allow(`a`) {
		t.Fatal(`超过限额应拒绝`)
	}
	if !l.Allow(`b`) {
		t.Fatal(`不同 key 独立计数`)
	}
	l.Reset(`a`)
	if !l.Allow(`a`) {
		t.Fatal(`Reset 后应重新放行`)
	}
	if !NewKeyLimiter(0, time.Minute).Allow(`x`) {
		t.Fatal(`limit<=0 应始终放行`)
	}
}

func TestRateLimitMiddlewareReturns429(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(`/limited`, RateLimit(1, time.Minute), func(c *gin.Context) { c.Status(http.StatusOK) })
	for i, want := range []int{http.StatusOK, http.StatusTooManyRequests} {
		req := httptest.NewRequest(http.MethodGet, `/limited`, nil)
		req.RemoteAddr = `192.0.2.10:1234`
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf(`第 %d 次状态 = %d，期望 %d`, i+1, rec.Code, want)
		}
	}
}
