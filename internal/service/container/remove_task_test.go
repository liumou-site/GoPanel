// remove_task_test.go 批量删除容器的候选归集与强制删除经伪引擎的单测。
package container

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestResolveRemoveContainers 删除候选归集：按当前容器清单匹配名称，未知 ID 保留空白名。
func TestResolveRemoveContainers(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, listFixture())
	s := &Service{}

	items := s.resolveRemoveContainers([]string{`c11111111111`, `no-such-id`})
	if items == nil {
		t.Fatal("候选应返回数据（非 nil）")
	}
	if len(items) != 2 {
		t.Fatalf("应归集 2 条，实际 %+v", items)
	}
	if strings.Compare(items[0].ID, `c11111111111`) != 0 || strings.Compare(items[0].Name, `web-alpha`) != 0 {
		t.Errorf("命中候选应带名称: %+v", items[0])
	}
	if strings.Compare(items[1].ID, `no-such-id`) != 0 || strings.Compare(items[1].Name, `no-such-id`) != 0 {
		t.Errorf("未知 ID 的名称应回退为 ID 本身: %+v", items[1])
	}
	_ = f
}

// TestRemoveContainerForce 强制删除容器：成功打 DELETE（force=1），失败透传。
func TestRemoveContainerForce(t *testing.T) {
	f := newFakeEngine(t)
	f.handle(`DELETE`, `/containers/c1`, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	f.handleJSON(`DELETE`, `/containers/gone`, http.StatusNotFound,
		map[string]string{`message`: `No such container: gone`})
	s := &Service{}
	stubCollect(s)

	if err := s.RemoveContainerForce(context.Background(), `c1`); err != nil {
		t.Fatalf("RemoveContainerForce 不应报错: %v", err)
	}
	last := f.lastRequest()
	if strings.Compare(last.Path, `/containers/c1`) != 0 || strings.Compare(last.Method, http.MethodDelete) != 0 {
		t.Errorf("请求 = %s %s", last.Method, last.Path)
	}
	if !strings.Contains(last.RawQuery, `force`) {
		t.Errorf("force 应透传，query = %q", last.RawQuery)
	}
	if err := s.RemoveContainerForce(context.Background(), `gone`); err == nil {
		t.Error("引擎报错时应返回错误")
	}
}

// TestContainerRemoveHelpers 任务命令与结果文案纯函数。
func TestContainerRemoveHelpers(t *testing.T) {
	if cmd := containerRemoveCommand(`c1`); strings.Compare(cmd, `DELETE /containers/c1?force=1（删除容器）`) != 0 {
		t.Errorf("命令文案 = %q", cmd)
	}
	got := containerRemoveSummary(ContainerRemoveResult{Deleted: 2, Failed: 1})
	want := `删除完成：成功 2 个，失败 1 个（失败明细见任务日志）`
	if strings.Compare(got, want) != 0 {
		t.Errorf("汇总文案 = %q，期望 %q", got, want)
	}
	if got = containerRemoveSummary(ContainerRemoveResult{Deleted: 1}); strings.Compare(got, `删除完成：成功 1 个`) != 0 {
		t.Errorf("全成功汇总 = %q", got)
	}
}
