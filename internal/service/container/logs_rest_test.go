// logs_rest_test.go 容器 / 编排日志 REST 拉取经伪引擎的单测。
package container

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// mountContainerLogs 挂载单容器的 inspect + logs 路由。
// tty 决定日志流是原始行流（TTY）还是 stdcopy 多路复用帧（非 TTY）。
func mountContainerLogs(f *fakeEngine, id string, tty bool, logBody []byte) {
	inspect := &container.InspectResponse{ID: id, Config: &container.Config{Tty: tty}}
	f.handleJSON(`GET`, `/containers/`+id+`/json`, http.StatusOK, inspect)
	f.handle(`GET`, `/containers/`+id+`/logs`, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(`Content-Type`, `application/vnd.docker.raw-stream`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(logBody)
	})
}

// TestContainerLogsNonTTY 非 TTY 容器按 stdcopy 帧拆流，查询参数透传引擎。
func TestContainerLogsNonTTY(t *testing.T) {
	f := newFakeEngine(t)
	body := append(muxFrame(1, "hello\n"), muxFrame(2, "world\n")...)
	mountContainerLogs(f, `c11111111111`, false, body)
	s := &Service{}

	res, err := s.ContainerLogs(containerdata.LogQuery{
		Type: `container`, Container: `c11111111111`,
		Tail: 200, Since: `10m`, Until: `2030-01-01T00:00:00Z`, Timestamps: true,
	})
	// 错误与数据双 nil 都要查
	if err != nil {
		t.Fatalf("ContainerLogs 不应报错: %v", err)
	}
	if res == nil {
		t.Fatal("ContainerLogs 成功时不应返回 nil 数据")
	}
	if strings.Compare(res.Logs, "hello\nworld\n") != 0 {
		t.Errorf("日志内容 = %q，期望 %q", res.Logs, "hello\nworld\n")
	}
	if res.Truncated {
		t.Error("小日志不应标记截断")
	}
	// 查询参数透传：tail / since / until / timestamps
	var logsReq *fakeRequest
	for i := range f.recorded() {
		if strings.HasSuffix(f.recorded()[i].Path, `/logs`) {
			logsReq = &f.recorded()[i]
		}
	}
	if logsReq == nil {
		t.Fatal("未发起日志请求")
	}
	for _, want := range []string{`tail=200`, `since=`, `until=`, `timestamps=1`} {
		if !strings.Contains(logsReq.RawQuery, want) {
			t.Errorf("日志请求缺少参数 %q，query = %q", want, logsReq.RawQuery)
		}
	}
}

// TestContainerLogsTTY TTY 容器走原始行流（无需拆帧）。
func TestContainerLogsTTY(t *testing.T) {
	f := newFakeEngine(t)
	mountContainerLogs(f, `c11111111111`, true, []byte("raw-one\nraw-two\n"))
	s := &Service{}

	res, err := s.ContainerLogs(containerdata.LogQuery{
		Type: `container`, Container: `c11111111111`, Tail: 0, Since: `all`,
	})
	if err != nil {
		t.Fatalf("ContainerLogs 不应报错: %v", err)
	}
	if res == nil || strings.Compare(res.Logs, "raw-one\nraw-two\n") != 0 {
		t.Errorf("TTY 日志 = %+v，期望 raw-one\\nraw-two\\n", res)
	}
	// since=all 视为全部，不应透传 since 参数
	for _, r := range f.recorded() {
		if strings.HasSuffix(r.Path, `/logs`) && strings.Contains(r.RawQuery, `since=`) {
			t.Errorf("since=all 不应透传给引擎，query = %q", r.RawQuery)
		}
	}
}

// TestCollectStreamTruncated 超过累计字节上限时置 truncated 并停止读取。
//
// 注意（现状行为）：截断靠 cancel() 中止读取，流式链路会把 ctx 取消作为错误
// 逐层返回，因此 REST 层 ContainerLogs 会得到 context.Canceled 而不是截断视图
// （疑似缺陷：LogsResult.Truncated 在 REST 路径不可达），这里按现状固化行为。
func TestCollectStreamTruncated(t *testing.T) {
	f := newFakeEngine(t)
	line := strings.Repeat(`x`, 1000) + "\n"
	big := strings.Repeat(line, 9000) // ≈9MB，超过 logCollectMax(8MB)
	mountContainerLogs(f, `c11111111111`, true, []byte(big))
	s := &Service{}

	logs, truncated, err := s.collectStream(containerdata.LogQuery{
		Type: `container`, Container: `c11111111111`, Tail: 0,
	})
	if !truncated {
		t.Error("超过上限应置 truncated")
	}
	if int64(len(logs)) > logCollectMax {
		t.Errorf("截断后仍收集了 %d 字节，超过上限 %d", len(logs), logCollectMax)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("截断时流式链路应返回 context.Canceled，实际 %v", err)
	}
}

// TestContainerLogsInvalidQuery 非法查询参数在访问引擎前被拒绝。
func TestContainerLogsInvalidQuery(t *testing.T) {
	f := newFakeEngine(t)
	s := &Service{}

	cases := []containerdata.LogQuery{
		{Type: `container`, Container: `c1`, Tail: -1},
		{Type: `container`, Container: `c1`, Tail: logTailMax + 1},
		{Type: `bogus`, Container: `c1`},
		{Type: `container`, Container: ``},
		{Type: `compose`, Compose: ``},
		{Type: `container`, Container: `c1`, Since: `yesterday`},
	}
	for _, q := range cases {
		res, err := s.ContainerLogs(q)
		if err == nil {
			t.Errorf("非法查询 %+v 应返回错误", q)
			continue
		}
		if res != nil {
			t.Errorf("出错时不应返回数据，实际 %+v", res)
		}
	}
	if got := f.recorded(); len(got) != 0 {
		t.Errorf("非法查询不应访问引擎，实际 %v", got)
	}
}

// composeFixture 编排项目 demo 下两个容器（乱序 + 一个异项目 + 一个无标签）。
func composeFixture() []container.Summary {
	return []container.Summary{
		{ID: `c22222222222`, Names: []string{`/demo-zeta`},
			Labels: map[string]string{composeLabelProject: `demo`, composeLabelService: `zeta`}},
		{ID: `c11111111111`, Names: []string{`/demo-alpha`},
			Labels: map[string]string{composeLabelProject: `demo`, composeLabelService: `alpha`}},
		{ID: `c33333333333`, Names: []string{`/other-1`},
			Labels: map[string]string{composeLabelProject: `other`}},
		{ID: `c44444444444`, Names: []string{`/plain`}},
	}
}

// TestComposeLogsAggregated 多容器日志合并：按名称排序、每行带 [容器名] 前缀，
// 单容器失败写错误行不中断整体。
func TestComposeLogsAggregated(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, composeFixture())
	mountContainerLogs(f, `c11111111111`, true, []byte("a1\na2\n"))
	mountContainerLogs(f, `c22222222222`, true, []byte("z1\n"))
	s := &Service{}

	res, err := s.ComposeLogs(containerdata.LogQuery{Type: `compose`, Compose: `demo`, Tail: 0})
	if err != nil {
		t.Fatalf("ComposeLogs 不应报错: %v", err)
	}
	if res == nil {
		t.Fatal("ComposeLogs 成功时不应返回 nil 数据")
	}
	lines := strings.Split(strings.TrimSuffix(res.Logs, "\n"), "\n")
	// demo 项目只有 c111… 与 c222…（c333… 标签是 other 项目、c444… 无标签）
	want := []string{`[demo-alpha] a1`, `[demo-alpha] a2`, `[demo-zeta] z1`}
	if len(lines) != len(want) {
		t.Fatalf("聚合日志 = %q，期望 %d 行", res.Logs, len(want))
	}
	for i := range want {
		if strings.Compare(lines[i], want[i]) != 0 {
			t.Errorf("第 %d 行 = %q，期望 %q", i, lines[i], want[i])
		}
	}
}

// TestComposeLogsPartialFailure 项目内单容器读取失败写错误行继续，不中断整体。
func TestComposeLogsPartialFailure(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, composeFixture())
	mountContainerLogs(f, `c11111111111`, true, []byte("a1\n"))
	// zeta 的 inspect 500 → 读取日志失败行
	f.handleJSON(`GET`, `/containers/c22222222222/json`, http.StatusInternalServerError,
		map[string]string{`message`: `boom`})
	s := &Service{}

	res, err := s.ComposeLogs(containerdata.LogQuery{Type: `compose`, Compose: `demo`, Tail: 0})
	if err != nil {
		t.Fatalf("部分失败不应整体报错: %v", err)
	}
	if res == nil || !strings.Contains(res.Logs, `[demo-alpha] a1`) {
		t.Fatalf("聚合日志缺少成功容器行: %+v", res)
	}
	if !strings.Contains(res.Logs, `[demo-zeta] 读取日志失败`) {
		t.Errorf("失败容器应有错误行，实际 %q", res.Logs)
	}
}

// TestComposeLogsEmptyProject 项目下没有容器时返回可读错误。
func TestComposeLogsEmptyProject(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, composeFixture())
	s := &Service{}

	res, err := s.ComposeLogs(containerdata.LogQuery{Type: `compose`, Compose: `no-such`, Tail: 0})
	if err == nil {
		t.Fatal("空项目应返回错误")
	}
	if res != nil {
		t.Errorf("出错时不应返回数据，实际 %+v", res)
	}
	if !strings.Contains(err.Error(), `没有容器`) {
		t.Errorf("错误应说明没有容器，实际 %v", err)
	}
}
