package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	oplogsvc "cnb.cool/liumou178/GoPanel/internal/service/operationlog"
)

// fakeWriter 捕捉异步落库的操作日志（不依赖数据库）。
type fakeWriter struct {
	ch chan *ngingdata.OperationLog
}

func newFakeWriter() *fakeWriter {
	return &fakeWriter{ch: make(chan *ngingdata.OperationLog, 8)}
}

func (f *fakeWriter) Add(m *ngingdata.OperationLog) error {
	f.ch <- m
	return nil
}

// capture 等待一条写入（异步，给足 2 秒）。
func (f *fakeWriter) capture(t *testing.T) *ngingdata.OperationLog {
	t.Helper()
	select {
	case m := <-f.ch:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("等待操作日志写入超时")
		return nil
	}
}

// setupMiddleware 用假仓储替换服务单例，返回引擎与该假实现。
func setupMiddleware(t *testing.T) (*gin.Engine, *fakeWriter) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := newFakeWriter()
	svc := oplogsvc.Svc()
	svc.SetRepo(w)
	svc.SetEnabled(true)
	t.Cleanup(func() { svc.SetRepo(nil) })
	g := gin.New()
	g.Use(OperationLog())
	// 清空队列：避免上一个用例的异步记录串到本用例（同一服务单例）
	drain(w)
	return g, w
}

func TestOperationLogRecordsWrite(t *testing.T) {
	g, w := setupMiddleware(t)
	g.POST(`/api/proxy/:id`, func(c *gin.Context) {
		c.Set(CtxUserID, `admin`)
		c.Status(http.StatusNoContent)
	})
	g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, `/api/proxy/7`, nil))

	m := w.capture(t)
	if m.Username != `admin` || m.Method != `POST` || m.Status != http.StatusNoContent {
		t.Fatalf("字段不符: user=%q method=%q status=%d", m.Username, m.Method, m.Status)
	}
	// 记录路由模板而非带 ID 的真实路径，便于聚合统计
	if m.Path != `/api/proxy/:id` {
		t.Errorf("应记录路由模板，实际 %q", m.Path)
	}
	if m.Category != ngingdata.OperationCategoryWrite || m.Success != `Y` {
		t.Errorf("分类/成功标记不符: %q/%q", m.Category, m.Success)
	}
}

func TestOperationLogSkipsReadAndLogin(t *testing.T) {
	g, w := setupMiddleware(t)
	g.GET(`/api/proxy`, func(c *gin.Context) { c.Status(http.StatusOK) })
	g.POST(`/api/auth/login`, func(c *gin.Context) { c.Status(http.StatusOK) })
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, `/api/proxy`, nil),
		httptest.NewRequest(http.MethodPost, `/api/auth/login`, nil),
	} {
		g.ServeHTTP(httptest.NewRecorder(), req)
	}
	select {
	case m := <-w.ch:
		t.Fatalf("不该记录: %+v", m)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestRecordBlock(t *testing.T) {
	g, w := setupMiddleware(t)
	g.POST(`/api/proxy`, func(c *gin.Context) {
		RecordBlock(c, ngingdata.OperationActionBlockEntry, `安全入口路径无效`, http.StatusUnauthorized)
		c.Status(http.StatusUnauthorized)
	})
	g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, `/api/proxy`, nil))

	// 该请求是 POST（写方法），会同时产出「写操作」与「拦截」两条记录，
	// 这里只认拦截那条
	var m *ngingdata.OperationLog
	for i := 0; i < 2; i++ {
		got := w.capture(t)
		if got.Category == ngingdata.OperationCategoryBlock {
			m = got
		}
	}
	if m == nil {
		t.Fatal("未记录拦截事件")
	}
	if m.Action != ngingdata.OperationActionBlockEntry {
		t.Fatalf("拦截记录分类/动作不符: %q/%q", m.Category, m.Action)
	}
	if m.Message != `安全入口路径无效` || m.Success != `N` {
		t.Errorf("拦截原因/成功标记不符: %q/%q", m.Message, m.Success)
	}
}

// drain 丢弃队列中残留的记录。
func drain(w *fakeWriter) {
	for {
		select {
		case <-w.ch:
		default:
			return
		}
	}
}

func TestResultMessage(t *testing.T) {
	g := gin.New()
	var plain, withErr string
	g.POST(`/api/a`, func(c *gin.Context) {
		c.Status(http.StatusForbidden)
		plain = resultMessage(c, http.StatusForbidden)
	})
	g.POST(`/api/b`, func(c *gin.Context) {
		_ = c.Error(errBoom{})
		withErr = resultMessage(c, http.StatusBadRequest)
	})
	g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, `/api/a`, nil))
	g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, `/api/b`, nil))
	if plain != `无访问权限` {
		t.Errorf("403 无错误链应给通用结论，实际 %q", plain)
	}
	if !strings.Contains(withErr, `boom`) {
		t.Errorf("应优先取错误链文案，实际 %q", withErr)
	}
}

type errBoom struct{}

func (errBoom) Error() string { return `boom` }
