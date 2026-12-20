// query_handlers_test.go 查询类接口参数解析与错误透出回归的单测。
package container

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// newTestRouter 构造注册了容器域路由的 gin 引擎。
func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	New(nil).Register(r.Group(`/api/manager/container`))
	return r
}

// doRequest 发起请求并返回响应记录。
func doRequest(r *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
	req.Header.Set(`Content-Type`, `application/json`)
	r.ServeHTTP(w, req)
	return w
}

// TestIntQueryAndBoolQuery 查询参数解析：默认值、非法值与布尔取值。
func TestIntQueryAndBoolQuery(t *testing.T) {
	newCtx := func(rawQuery string) *gin.Context {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, `/?`+rawQuery, nil)
		return c
	}

	// intQuery：缺失 / 非法 / 非正回退默认值
	if got := intQuery(newCtx(``), `tail`, 200); got != 200 {
		t.Errorf("缺失参数应回退默认值，实际 %d", got)
	}
	if got := intQuery(newCtx(`tail=abc`), `tail`, 200); got != 200 {
		t.Errorf("非法参数应回退默认值，实际 %d", got)
	}
	if got := intQuery(newCtx(`tail=-5`), `tail`, 200); got != 200 {
		t.Errorf("非正参数应回退默认值，实际 %d", got)
	}
	if got := intQuery(newCtx(`tail=50`), `tail`, 200); got != 50 {
		t.Errorf("合法参数应生效，实际 %d", got)
	}

	// boolQuery：1/true/yes/on（大小写不敏感）为真
	for _, q := range []string{`a=1`, `a=true`, `a=YES`, `a=On`} {
		if !boolQuery(newCtx(q), `a`) {
			t.Errorf("%s 应解析为 true", q)
		}
	}
	for _, q := range []string{``, `a=0`, `a=false`, `a=maybe`} {
		if boolQuery(newCtx(q), `a`) {
			t.Errorf("%q 应解析为 false", q)
		}
	}
}

// TestLogQueryFromQuery 查询参数装配为日志查询结构体。
func TestLogQueryFromQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet,
		`/?tail=50&since=%2010m%20&until=2030-01-01T00:00:00Z&timestamps=ON`, nil)

	q := logQueryFromQuery(c, `container`, `c123`)
	if strings.Compare(q.Type, `container`) != 0 || strings.Compare(q.Container, `c123`) != 0 || strings.Compare(q.Compose, `c123`) != 0 {
		t.Errorf("目标装配异常: %+v", q)
	}
	if q.Tail != 50 {
		t.Errorf("tail = %d，期望 50", q.Tail)
	}
	if strings.Compare(q.Since, `10m`) != 0 {
		t.Errorf("since 应去空白，实际 %q", q.Since)
	}
	if strings.Compare(q.Until, `2030-01-01T00:00:00Z`) != 0 {
		t.Errorf("until = %q", q.Until)
	}
	if !q.Timestamps {
		t.Error("timestamps=ON 应为 true")
	}

	// 缺省 tail 用默认值
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodGet, `/`, nil)
	if got := logQueryFromQuery(c2, `compose`, `demo`).Tail; got != 200 {
		t.Errorf("tail 默认值 = %d，期望 200", got)
	}
}

// TestQueryHandlersEngineError 引擎不可达时错误透出底层原因（错误透出改动的回归），
// 不允许吞掉原因只报通用「连接失败」。
func TestQueryHandlersEngineError(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	cases := []struct {
		method string
		path   string
		prefix string
	}{
		{http.MethodGet, `/api/manager/container/info`, `连接容器引擎失败`},
		{http.MethodPost, `/api/manager/container/info/refresh`, `连接容器引擎失败`},
		{http.MethodGet, `/api/manager/container/containers`, `查询容器列表失败`},
		{http.MethodGet, `/api/manager/container/images`, `查询镜像列表失败`},
		{http.MethodGet, `/api/manager/container/networks`, `查询网络列表失败`},
		{http.MethodGet, `/api/manager/container/volumes`, `查询卷列表失败`},
	}
	for _, tc := range cases {
		w := doRequest(r, tc.method, tc.path)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s %s 应返回 500，实际 %d（%s）", tc.method, tc.path, w.Code, w.Body.String())
			continue
		}
		body := w.Body.String()
		if !strings.Contains(body, `请求处理失败: `) || strings.Contains(body, `服务内部错误`) {
			t.Errorf("%s %s 应返回带脱敏原因的失败文案，实际 %s", tc.method, tc.path, body)
		}
		// 底层原因（socket 路径）不得泄露给客户端
		if strings.Contains(body, `nonexistent`) {
			t.Errorf("%s %s 不应泄露底层错误细节，实际 %s", tc.method, tc.path, body)
		}
		if strings.Compare(tc.path, `/api/manager/container/networks`) == 0 {
			if got := w.Header().Get(`Cache-Control`); strings.Compare(got, `no-store`) != 0 {
				t.Errorf("网络列表应禁止缓存，Cache-Control = %q", got)
			}
		}
	}
}

// TestQueryHandlerBadParams 缺必填参数直接 400，不访问引擎。
func TestQueryHandlerBadParams(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodPost, `/api/manager/container/container_action`, `id 与 action 参数不能为空`},
		{http.MethodGet, `/api/manager/container/container_logs`, `id 参数不能为空`},
		{http.MethodPost, `/api/manager/container/image_remove`, `id 参数不能为空`},
	}
	for _, tc := range cases {
		w := doRequest(r, tc.method, tc.path)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s %s 应返回 400，实际 %d（%s）", tc.method, tc.path, w.Code, w.Body.String())
			continue
		}
		if !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s 提示应含 %q，实际 %s", tc.method, tc.path, tc.want, w.Body.String())
		}
	}
}

// TestRuntimeHandlerUnreachable 引擎不可达时接口仍 200，以 reachable=false 表达。
func TestRuntimeHandlerUnreachable(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	w := doRequest(r, http.MethodGet, `/api/manager/container/runtime`)
	if w.Code != http.StatusOK {
		t.Fatalf("runtime 应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, `"reachable":false`) {
		t.Errorf("应标记不可达，实际 %s", body)
	}
	if !strings.Contains(body, `无法连接引擎`) {
		t.Errorf("应给出不可达原因，实际 %s", body)
	}
	if got := w.Header().Get(`Cache-Control`); strings.Compare(got, `no-store`) != 0 {
		t.Errorf("运行时状态应禁止缓存，Cache-Control = %q", got)
	}
}

// TestRuntimeHandlerLXCCapabilities LXC 下关闭 Docker 镜像创建语义，并开放
// LXC 专用创建入口：容器页的「创建容器」按这两个开关选择创建流程。
func TestRuntimeHandlerLXCCapabilities(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///run/gopanel/lxc.sock`)
	r := newTestRouter()

	w := doRequest(r, http.MethodGet, `/api/manager/container/runtime`)
	if w.Code != http.StatusOK {
		t.Fatalf("runtime 应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{`"container_create":false`, `"lxc_container_create":true`} {
		if !strings.Contains(body, want) {
			t.Errorf("LXC 引擎能力位应含 %s，实际 %s", want, body)
		}
	}
}

// TestRuntimeHandlerDockerNoLXCCreate Docker 引擎不开放 LXC 专用创建入口。
func TestRuntimeHandlerDockerNoLXCCreate(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	w := doRequest(r, http.MethodGet, `/api/manager/container/runtime`)
	if w.Code != http.StatusOK {
		t.Fatalf("runtime 应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"lxc_container_create":false`) {
		t.Errorf("Docker 引擎不应开放 LXC 创建入口，实际 %s", w.Body.String())
	}
}

// TestDockerOnlyGateEngineUndetermined 引擎未确定（非法 DOCKER_HOST）时
// Docker 专属写接口被拒并指路，而不是放行后报「连接失败」。
func TestDockerOnlyGateEngineUndetermined(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `ftp://127.0.0.1:2375`)
	r := newTestRouter()

	w := doRequest(r, http.MethodPost, `/api/manager/container/daemon_restart`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("引擎未确定时应返回 400，实际 %d（%s）", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `容器引擎未确定`) {
		t.Errorf("应说明引擎未确定，实际 %s", w.Body.String())
	}
}
