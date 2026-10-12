package servicemgr

import (
	"testing"

	servicemgrdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
)

// container_select_test.go 容器候选匹配与选中策略测试。

func makeSummary(id, image, state string, hostNet bool) container.Summary {
	c := container.Summary{
		ID:     id,
		Names:  []string{`/` + id},
		Image:  image,
		State:  container.ContainerState(state),
		Status: state,
	}
	if hostNet {
		c.HostConfig.NetworkMode = `host`
	}
	return c
}

func TestImageMatches(t *testing.T) {
	if !imageMatches(`nginx:1.25-alpine`, []string{`nginx`, `openresty`}) {
		t.Fatal("nginx 镜像应命中 nginx 关键字")
	}
	if !imageMatches(`Library/NGINX:latest`, []string{`nginx`}) {
		t.Fatal("镜像名匹配应忽略大小写")
	}
	if imageMatches(`redis:7`, []string{`nginx`, `openresty`}) {
		t.Fatal("redis 镜像不应命中")
	}
	if imageMatches(`nginx:latest`, []string{`  `}) {
		t.Fatal("空白关键字不应命中")
	}
}

func TestMatchContainers(t *testing.T) {
	items := []container.Summary{
		makeSummary(`aaa`, `nginx:1.25`, `running`, true),
		makeSummary(`bbb`, `redis:7`, `running`, false),
		makeSummary(`ccc`, `docker.io/library/nginx`, `exited`, false),
	}
	got := matchContainers(items, []string{`nginx`})
	if len(got) != 2 || got[0].ID != `aaa` || got[1].ID != `ccc` {
		t.Fatalf("应命中 2 个 nginx 容器（含已停止）: %v", got)
	}
}

func TestDefaultContainerPriority(t *testing.T) {
	running := makeSummary(`r`, `nginx`, `running`, false)
	exited := makeSummary(`x`, `nginx`, `exited`, false)
	hostRunning := makeSummary(`hr`, `nginx`, `running`, true)
	hostExited := makeSummary(`hx`, `nginx`, `exited`, true)

	// host 网络 + 运行中 最优先
	if got := defaultContainer([]*container.Summary{&running, &hostExited, &hostRunning}); got.ID != `hr` {
		t.Fatalf("host 网络运行中应最优先: %s", got.ID)
	}
	// 无运行中 → host 网络任意状态
	if got := defaultContainer([]*container.Summary{&running, &hostExited}); got.ID != `hx` {
		t.Fatalf("无 host 运行中时选 host 任意状态: %s", got.ID)
	}
	// 无 host → 运行中
	if got := defaultContainer([]*container.Summary{&exited, &running}); got.ID != `r` {
		t.Fatalf("无 host 时选运行中: %s", got.ID)
	}
	// 全部退出 → 首个候选
	if got := defaultContainer([]*container.Summary{&exited}); got.ID != `x` {
		t.Fatalf("全部退出时选首个: %s", got.ID)
	}
	// 无候选 → nil
	if defaultContainer(nil) != nil {
		t.Fatal("无候选应返回 nil")
	}
}

func TestSelectContainerPreferred(t *testing.T) {
	a := makeSummary(`aaa`, `nginx`, `running`, false)
	b := makeSummary(`bbb`, `nginx`, `running`, true)
	cands := []*container.Summary{&a, &b}
	// 命中候选 ID → 精确选中
	if got := selectContainer(cands, `bbb`); got == nil || got.ID != `bbb` {
		t.Fatalf("应按 ID 精确选中: %v", got)
	}
	// 未命中 → 回退默认选择（host 网络优先）
	if got := selectContainer(cands, `zzz`); got == nil || got.ID != `bbb` {
		t.Fatalf("未命中 ID 应回退默认选择: %v", got)
	}
	// 空 ID → 默认选择
	if got := selectContainer(cands, ``); got == nil || got.ID != `bbb` {
		t.Fatalf("空 ID 应回退默认选择: %v", got)
	}
}

func TestCandidateList(t *testing.T) {
	a := makeSummary(`aaa`, `nginx:1.25`, `running`, true)
	got := candidateList([]*container.Summary{&a})
	if len(got) != 1 {
		t.Fatalf("候选列表长度不符: %d", len(got))
	}
	if got[0].ID != `aaa` || got[0].Name != `aaa` || got[0].Image != `nginx:1.25` ||
		got[0].State != `running` || !got[0].HostNetwork {
		t.Fatalf("候选字段组装不符: %+v", got[0])
	}
	// 空输入返回空切片（非 nil，保证 JSON 为 []）
	if empty := candidateList(nil); empty == nil || len(empty) != 0 {
		t.Fatal("空输入应返回空切片")
	}
}

func TestStatusSelectionFields(t *testing.T) {
	// statusOf 组装候选列表与选中容器（多实例场景）
	running := makeSummary(`nginx-run`, `nginx:1.25`, `running`, false)
	hostRunning := makeSummary(`nginx-host`, `nginx:1.25`, `running`, true)
	s := NewService()
	s.listFn = func() []container.Summary {
		return []container.Summary{running, hostRunning}
	}
	s.systemdFn = func() bool { return false }

	entry := findEntry(`nginx`)
	if entry == nil {
		t.Fatal("清单中应有 nginx")
	}
	st := s.statusOf(entry, s.listFn(), ``)
	if st.RunMode != servicemgrdata.ModeDocker {
		t.Fatalf("存在运行中容器时应判为 docker 模式: %s", st.RunMode)
	}
	// 默认选中 host 网络实例
	if st.SelectedContainer != `nginx-host` {
		t.Fatalf("默认应选中 host 网络实例: %s", st.SelectedContainer)
	}
	if len(st.Containers) != 2 {
		t.Fatalf("候选列表应为 2: %d", len(st.Containers))
	}
	// 指定 ID 选中非默认实例
	st = s.statusOf(entry, s.listFn(), `nginx-run`)
	if st.SelectedContainer != `nginx-run` {
		t.Fatalf("指定 ID 应回退默认选择: %s", st.SelectedContainer)
	}
}
