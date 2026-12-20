// more_handlers_test.go 详情 / 导出 / 清理 / 统计接口的参数校验与错误分支单测。
package container

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// httptestJSON 以指定 JSON 文本发起请求（伪造非法请求体用）。
func httptestJSON(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(`Content-Type`, `application/json`)
	r.ServeHTTP(w, req)
	return w
}

// TestDetailHandlersMissingParams 详情接口缺必填参数直接 400。
func TestDetailHandlersMissingParams(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	cases := []struct {
		path string
		want string
	}{
		{`/api/manager/container/container_detail`, `id 参数不能为空`},
		{`/api/manager/container/image_detail`, `id 参数不能为空`},
		{`/api/manager/container/network_detail`, `id 参数不能为空`},
		{`/api/manager/container/volume_detail`, `name 参数不能为空`},
		{`/api/manager/container/container_export`, `id 参数不能为空`},
		{`/api/manager/container/container_size`, `id 参数不能为空`},
		{`/api/manager/container/container_stats`, `id 参数不能为空`},
	}
	for _, tc := range cases {
		w := doRequest(r, http.MethodGet, tc.path)
		if w.Code != http.StatusBadRequest {
			t.Errorf("GET %s 应返回 400，实际 %d（%s）", tc.path, w.Code, w.Body.String())
			continue
		}
		if !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("GET %s 提示应含 %q，实际 %s", tc.path, tc.want, w.Body.String())
		}
	}
}

// TestDetailHandlersEngineError 详情接口引擎报错时透出底层原因。
func TestDetailHandlersEngineError(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	cases := []struct {
		path   string
		prefix string
	}{
		{`/api/manager/container/container_detail?id=c1`, `读取容器详情失败`},
		{`/api/manager/container/image_detail?id=i1`, `读取镜像详情失败`},
		{`/api/manager/container/network_detail?id=n1`, `读取网络详情失败`},
		{`/api/manager/container/volume_detail?name=v1`, `读取卷详情失败`},
		{`/api/manager/container/container_export?id=c1`, `导出容器配置失败`},
		{`/api/manager/container/container_export_all`, `导出容器配置失败`},
		{`/api/manager/container/container_size?id=c1`, `查询容器磁盘占用失败`},
		// container_stats 不在此列：单容器采样失败按 0 处理不报错（见
		// TestContainerStatsViaEngine 的容错断言）
	}
	for _, tc := range cases {
		w := doRequest(r, http.MethodGet, tc.path)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("GET %s 应返回 500，实际 %d（%s）", tc.path, w.Code, w.Body.String())
			continue
		}
		body := w.Body.String()
		if !strings.Contains(body, `请求处理失败: `) || strings.Contains(body, `服务内部错误`) {
			t.Errorf("GET %s 应返回带脱敏原因的失败文案，实际 %s", tc.path, body)
		}
		if strings.Contains(body, `nonexistent`) {
			t.Errorf("GET %s 不应向客户端泄露底层错误细节，实际 %s", tc.path, body)
		}
	}
}

// TestCleanHandlersBadParams 清理接口参数校验（模式 / 类型 / 清单）。
func TestCleanHandlersBadParams(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	// 清理候选：mode / kind 不合法
	w := doRequest(r, http.MethodGet, `/api/manager/container/image_clean?mode=bogus`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `mode 参数不合法`) {
		t.Errorf("非法 mode 应 400，实际 %d（%s）", w.Code, w.Body.String())
	}
	w = doRequest(r, http.MethodGet, `/api/manager/container/infra_clean?kind=bogus`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `kind 参数不合法`) {
		t.Errorf("非法 kind 应 400，实际 %d（%s）", w.Code, w.Body.String())
	}

	// 批量清理提交：请求体非法
	w = httptestJSON(r, http.MethodPost, `/api/manager/container/image_clean`, `not-json`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `请求参数不合法`) {
		t.Errorf("非法请求体应 400，实际 %d（%s）", w.Code, w.Body.String())
	}
	w = httptestJSON(r, http.MethodPost, `/api/manager/container/infra_clean`, `not-json`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `请求参数不合法`) {
		t.Errorf("非法请求体应 400，实际 %d（%s）", w.Code, w.Body.String())
	}
}

// TestImageCleanSubmitEmpty 批量清理未选任何目标时给出指引。
func TestImageCleanSubmitEmpty(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	w := httptestJSON(r, http.MethodPost, `/api/manager/container/image_clean`, `{}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `请选择要清理的镜像`) {
		t.Errorf("未选目标应给出指引，实际 %d（%s）", w.Code, w.Body.String())
	}
	w = httptestJSON(r, http.MethodPost, `/api/manager/container/infra_clean`, `{"kind":"volume"}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `请选择要清理的资源`) {
		t.Errorf("未选资源应给出指引，实际 %d（%s）", w.Code, w.Body.String())
	}
	w = httptestJSON(r, http.MethodPost, `/api/manager/container/infra_clean`, `{"kind":"bogus","ids":["x"]}`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("非法 kind 应 400，实际 %d（%s）", w.Code, w.Body.String())
	}
}

// TestWriteHandlersEngineError 写操作（动作 / 日志 / 删镜像）引擎报错时透出底层原因。
func TestWriteHandlersEngineError(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	setupTaskDB(t)
	r := newTestRouter()

	cases := []struct {
		method string
		path   string
		prefix string
	}{
		{http.MethodPost, `/api/manager/container/container_action?id=c1&action=remove`, `容器操作失败`},
		{http.MethodGet, `/api/manager/container/container_logs?id=c1`, `读取容器日志失败`},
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
		if strings.Contains(body, `nonexistent`) {
			t.Errorf("%s %s 不应向客户端泄露底层错误细节，实际 %s", tc.method, tc.path, body)
		}
	}
	// build_cache_prune 已转为后台任务：引擎不可达不再让 HTTP 请求报错，
	// 而是立即返回任务 ID，失败原因写进任务记录（见 PruneBuildCacheTask）
	wPrune := doRequest(r, http.MethodPost, `/api/manager/container/build_cache_prune`)
	if wPrune.Code != http.StatusOK || !strings.Contains(wPrune.Body.String(), `task_id`) {
		t.Errorf("build_cache_prune 应返回 200 + task_id，实际 %d（%s）", wPrune.Code, wPrune.Body.String())
	}
	// image_remove 按现状只报通用错误（未透出底层原因，与其它接口不一致）
	w := doRequest(r, http.MethodPost, `/api/manager/container/image_remove?id=i1`)
	if w.Code != http.StatusInternalServerError ||
		!strings.Contains(w.Body.String(), `删除镜像失败`) {
		t.Errorf("删镜像失败应返回 500 通用错误，实际 %d（%s）", w.Code, w.Body.String())
	}
}

// TestContainerActionInvalidAction 非法动作在服务层被拒：状态码 500，对外统一内部错误文案。
func TestContainerActionInvalidAction(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	w := doRequest(r, http.MethodPost, `/api/manager/container/container_action?id=c1&action=bogus`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("非法 action 应返回 500，实际 %d（%s）", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `请求处理失败: `) || !strings.Contains(w.Body.String(), `不支持的操作`) {
		t.Errorf("应返回带具体原因的失败文案，实际 %s", w.Body.String())
	}
}

// TestContainerStatsHandlerTolerant 资源使用率接口对采样失败容忍：
// 引擎不可达时仍 200 返回 0 值（单容器失败按 0 处理，不中断整体）。
func TestContainerStatsHandlerTolerant(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///nonexistent/gopanel-test/docker.sock`)
	r := newTestRouter()

	w := doRequest(r, http.MethodGet, `/api/manager/container/container_stats?id=c1`)
	if w.Code != http.StatusOK {
		t.Fatalf("采样失败应 200 容忍，实际 %d（%s）", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, `"id":"c1"`) || !strings.Contains(body, `"cpu":0`) {
		t.Errorf("应返回 0 值统计，实际 %s", body)
	}
}

// TestLogsTicket 日志流票据签发成功返回票据与过期时间。
func TestLogsTicket(t *testing.T) {
	r := newTestRouter()
	w := doRequest(r, http.MethodPost, `/api/manager/container/logs_ticket`)
	if w.Code != http.StatusOK {
		t.Fatalf("签发票据应返回 200，实际 %d（%s）", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, `ticket`) || !strings.Contains(body, `expires_at`) {
		t.Errorf("响应应含票据与过期时间，实际 %s", body)
	}
}

// TestExportHelpers 导出辅助纯函数（附件名与 ASCII 判定）。
func TestExportHelpers(t *testing.T) {
	if !isASCII(`web-demo-compose.yml`) {
		t.Error("ASCII 文件名应判定为 ASCII")
	}
	if isASCII(`容器配置.yml`) {
		t.Error("中文文件名不应判定为 ASCII")
	}
	// ASCII 文件名原样使用，非 ASCII 回退默认名并给出 UTF-8 转义
	got := contentDisposition(`web.yml`)
	if !strings.Contains(got, `filename="web.yml"`) {
		t.Errorf("ASCII 回退名异常: %s", got)
	}
	got = contentDisposition(`容器.yml`)
	if !strings.Contains(got, `filename="container-compose.yml"`) {
		t.Errorf("非 ASCII 应回退默认名，实际 %s", got)
	}
	if !strings.Contains(got, `filename*=UTF-8''`) {
		t.Errorf("缺少 UTF-8 文件名参数: %s", got)
	}
	if name := allArchiveName(); !strings.HasPrefix(name, `gopanel-containers-`) ||
		!strings.HasSuffix(name, `.zip`) {
		t.Errorf("全量包名 = %q", name)
	}
}

// TestSplitIDs 容器 ID 展开：重复 key 与逗号分隔，去重去空白。
func TestSplitIDs(t *testing.T) {
	got := splitIDs([]string{`a, b`, `b`, ``, ` c `})
	want := []string{`a`, `b`, `c`}
	if len(got) != len(want) {
		t.Fatalf("splitIDs = %v，期望 %v", got, want)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Errorf("splitIDs[%d] = %q，期望 %q", i, got[i], want[i])
		}
	}
	if empty := splitIDs(nil); len(empty) != 0 {
		t.Errorf("空入参应返回空列表，实际 %v", empty)
	}
}

// TestIsCleanKind 清理对象类型校验。
func TestIsCleanKind(t *testing.T) {
	for _, kind := range []string{
		containersvc.CleanKindContainer, containersvc.CleanKindImage,
		containersvc.CleanKindNetwork, containersvc.CleanKindVolume,
	} {
		if !isCleanKind(kind) {
			t.Errorf("%q 应为合法清理类型", kind)
		}
	}
	if isCleanKind(`bogus`) || isCleanKind(``) {
		t.Error("非法清理类型应被拒绝")
	}
}
