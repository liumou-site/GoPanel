package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// ginzap_test.go 访问日志与 panic 恢复中间件测试（zap 观察者内核捕获日志）。

// newObservedLogger 把全局 Logger 指向观察者内核并注册恢复，返回日志快照。
func newObservedLogger(t *testing.T) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	prev := logger.Logger
	logger.Logger = zap.New(core)
	t.Cleanup(func() { logger.Logger = prev })
	return logs
}

// newObservedEngine 搭建带观察者 logger 的 gin 引擎，返回引擎与日志快照。
// 中间件经全局 logger 输出，这里临时把全局 Logger 指向观察者内核。
func newObservedEngine(t *testing.T, handler gin.HandlerFunc) (*gin.Engine, *observer.ObservedLogs) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logs := newObservedLogger(t)
	engine := gin.New()
	engine.Use(requestIDStub(), AccessLog(), PanicRecovery())
	engine.Any(`/ok`, handler)
	return engine, logs
}

// requestIDStub 模拟 requestid 中间件写入固定 ID。
func requestIDStub() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(`request_id`, `test-rid`)
		c.Next()
	}
}

func findEntry(t *testing.T, logs *observer.ObservedLogs, msg string) observer.LoggedEntry {
	t.Helper()
	all := logs.All()
	for _, e := range all {
		if strings.Compare(e.Message, msg) == 0 {
			return e
		}
	}
	t.Fatalf("未找到日志 %q，共 %d 条", msg, len(all))
	return observer.LoggedEntry{}
}

func TestAccessLogInfo(t *testing.T) {
	engine, logs := newObservedEngine(t, func(c *gin.Context) {
		c.String(http.StatusOK, `ok`)
	})
	req := httptest.NewRequest(http.MethodGet, `/ok`, nil)
	req.Header.Set(`X-Request-ID`, `test-rid`)
	engine.ServeHTTP(httptest.NewRecorder(), req)

	e := findEntry(t, logs, `HTTP请求`)
	if e.Level != zapcore.InfoLevel {
		t.Fatalf("2xx 应记 info: %v", e.Level)
	}
	fields := e.ContextMap()
	if fields[`method`] != `GET` || fields[`path`] != `/ok` {
		t.Fatalf("method/path 字段不符: %#v", fields)
	}
	if fields[`status`] != int64(http.StatusOK) {
		t.Fatalf("status 字段不符: %#v", fields[`status`])
	}
	if fields[`request_id`] != `test-rid` {
		t.Fatalf("request_id 字段不符: %#v", fields[`request_id`])
	}
	if _, ok := fields[`latency`]; !ok {
		t.Fatal("应有耗时字段")
	}
}

func TestAccessLogQueryAndWarn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := newObservedLogger(t)
	engine := gin.New()
	engine.Use(AccessLog(), PanicRecovery())
	engine.GET(`/bad`, func(c *gin.Context) { c.JSON(http.StatusBadRequest, nil) })

	engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, `/bad?q=1`, nil))
	e := findEntry(t, logs, `HTTP请求`)
	if e.Level != zapcore.WarnLevel {
		t.Fatalf("4xx 应记 warn: %v", e.Level)
	}
	if e.ContextMap()[`query`] != `q=1` {
		t.Fatalf("query 字段不符: %#v", e.ContextMap())
	}
}

func TestAccessLogServerErrorLevel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := newObservedLogger(t)
	engine := gin.New()
	engine.Use(AccessLog(), PanicRecovery())
	engine.GET(`/err`, func(c *gin.Context) { c.JSON(http.StatusInternalServerError, nil) })

	engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, `/err`, nil))
	e := findEntry(t, logs, `HTTP请求`)
	if e.Level != zapcore.ErrorLevel {
		t.Fatalf("5xx 应记 error: %v", e.Level)
	}
}

func TestPanicRecovery(t *testing.T) {
	engine, logs := newObservedEngine(t, func(c *gin.Context) {
		panic(`boom`)
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, `/ok`, nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic 应恢复并返回 500: %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `请求处理失败`) || !strings.Contains(body, `boom`) {
		t.Fatalf("panic 响应应说明失败原因，实际 %s", body)
	}
	e := findEntry(t, logs, `HTTP处理panic`)
	if e.ContextMap()[`panic`] != `boom` {
		t.Fatalf("panic 字段不符: %#v", e.ContextMap())
	}
	if _, ok := e.ContextMap()[`stack`]; !ok {
		t.Fatal("应记录堆栈")
	}
}

func TestSanitizeQueryRedactsCredentials(t *testing.T) {
	got := sanitizeQuery(`ticket=ws-secret&password=p%40ss&key=plain-key&q=hello&api_key=k&access_token=t`)
	for _, secret := range []string{`ws-secret`, `p@ss`, `plain-key`, `api_key=k`, `access_token=t`} {
		if strings.Contains(got, secret) {
			t.Fatalf("查询串未脱敏: %s", got)
		}
	}
	if !strings.Contains(got, `q=hello`) {
		t.Fatalf("普通参数应保留: %s", got)
	}
	if strings.Compare(sanitizeQuery(`bad=%zz`), `[invalid-query-omitted]`) != 0 {
		t.Fatalf("非法查询串不应保留原文")
	}
}
