package container

import (
	"strings"
	"testing"

	"go.uber.org/goleak"
)

func TestComposeTargetsByKind(t *testing.T) {
	defer goleak.VerifyNone(t)
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: "unix:///var/run/docker.sock", Kind: "docker"},
		{Endpoint: "unix:///run/kiri/docker.sock", Kind: "kiri"},
		{Endpoint: "unix:///run/user/1002/podman/podman.sock", Kind: "podman", Owner: "liumou"},
	})()

	service := &Service{}
	all, err := service.composeTargets(``)
	if err != nil {
		t.Fatalf(`composeTargets 全部: %v`, err)
	}
	if len(all) != 3 {
		t.Fatalf(`全部端点应为 3，实际 %d`, len(all))
	}
	podman, err := service.composeTargets(`PODMAN`)
	if err != nil {
		t.Fatalf(`composeTargets podman: %v`, err)
	}
	if len(podman) != 1 || !strings.EqualFold(podman[0].Kind, `podman`) {
		t.Fatalf(`podman 过滤结果异常: %+v`, podman)
	}
	if podman[0].Owner != `liumou` {
		t.Fatalf(`podman 归属用户应为 liumou，实际 %q`, podman[0].Owner)
	}
	none, err := service.composeTargets(`lxc`)
	if err != nil {
		t.Fatalf(`composeTargets lxc: %v`, err)
	}
	if len(none) != 0 {
		t.Fatalf(`lxc 不应有编排端点，实际 %d`, len(none))
	}
}

func TestResolveCreateTargetByKind(t *testing.T) {
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: "unix:///var/run/docker.sock", Kind: "docker"},
		{Endpoint: "unix:///run/user/1002/podman/podman.sock", Kind: "podman", Owner: "liumou"},
	})()
	service := &Service{}

	// 每个类型只有一个可连端点：按类型即可唯一确定
	target, err := service.resolveCreateTarget(``, `kiri`)
	if err == nil {
		t.Fatalf(`kiri 无端点时应报错，实际返回 %+v`, target)
	}
	if !strings.Contains(err.Error(), `kiri`) {
		t.Fatalf(`错误信息应包含引擎类型，实际 %v`, err)
	}

	target, err = service.resolveCreateTarget(``, `podman`)
	if err != nil {
		t.Fatalf(`resolveCreateTarget podman: %v`, err)
	}
	if target.Endpoint != `unix:///run/user/1002/podman/podman.sock` || target.Owner != `liumou` {
		t.Fatalf(`podman 目标解析异常: %+v`, target)
	}
}

func TestResolveCreateTargetAmbiguousKind(t *testing.T) {
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: "unix:///run/user/1001/podman/podman.sock", Kind: "podman", Owner: "alice"},
		{Endpoint: "unix:///run/user/1002/podman/podman.sock", Kind: "podman", Owner: "liumou"},
	})()
	service := &Service{}
	_, err := service.resolveCreateTarget(``, `podman`)
	if err == nil {
		t.Fatal(`多个 podman 端点时应要求先选项目，实际未报错`)
	}
	if !strings.Contains(err.Error(), `先选中`) {
		t.Fatalf(`错误信息应提示先选中项目，实际 %v`, err)
	}
}

func TestComposeTaskKeyIncludesEndpoint(t *testing.T) {
	if got := composeTaskKey(``, `demo`); got != `demo` {
		t.Fatalf(`默认端点任务键应退化为项目名，实际 %q`, got)
	}
	got := composeTaskKey(`unix:///run/user/1002/podman/podman.sock`, `demo`)
	if !strings.HasPrefix(got, `unix:///run/user/1002/podman/podman.sock::`) {
		t.Fatalf(`任务键应包含端点前缀，实际 %q`, got)
	}
	// 同名项目在不同引擎上不能互相阻塞
	if got == composeTaskKey(`unix:///var/run/docker.sock`, `demo`) {
		t.Fatal(`不同端点的同名项目任务键不应相同`)
	}
}
