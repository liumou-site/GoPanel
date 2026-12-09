package container

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

func TestEngineTargetLabel(t *testing.T) {
	if got := (EngineTarget{Kind: `kiri`, Owner: `root`}).Label(); strings.Compare(got, `Kiri（系统共享）`) != 0 {
		t.Fatalf(`系统级 Kiri 应标注共享，实际 %q`, got)
	}
	if got := (EngineTarget{Kind: `podman`, Owner: `testuser`}).Label(); !strings.Contains(got, `testuser`) {
		t.Fatalf(`rootless Podman 应包含用户，实际 %q`, got)
	}
}

func TestResolveEngineTargetExplicit(t *testing.T) {
	old := availableEnginesFn
	defer func() { availableEnginesFn = old }()
	endpoint := `unix:///run/user/1004/podman/podman.sock`
	availableEnginesFn = func(string) []settingsdata.EngineCandidate {
		return []settingsdata.EngineCandidate{{
			Kind: settingsdata.KindPodman, Label: `testuser`, Endpoint: endpoint, Owner: `testuser`,
			Exists: true, Accessible: true,
		}}
	}
	target, err := resolveEngineTarget(endpoint)
	if err != nil {
		t.Fatalf(`解析目标引擎失败：%v`, err)
	}
	if strings.Compare(target.Kind, `podman`) != 0 || strings.Compare(target.Owner, `testuser`) != 0 || strings.Compare(target.Endpoint, endpoint) != 0 {
		t.Fatalf(`目标引擎解析错误：%+v`, target)
	}
}

func TestResolveEngineTargetRejectsRestrictedCandidate(t *testing.T) {
	old := availableEnginesFn
	defer func() { availableEnginesFn = old }()
	endpoint := `unix:///run/user/1004/kiri/docker.sock`
	availableEnginesFn = func(string) []settingsdata.EngineCandidate {
		return []settingsdata.EngineCandidate{{
			Kind: settingsdata.KindKiri, Endpoint: endpoint, Exists: true, Accessible: true,
			RestrictedReason: `Linux 上 Kiri 需要 root 守护进程`,
		}}
	}
	_, err := resolveEngineTarget(endpoint)
	if err == nil || !strings.Contains(err.Error(), `Kiri`) {
		t.Fatalf(`受限候选应拒绝，实际 err=%v`, err)
	}
}

func TestResolveEngineTargetRejectsUnknown(t *testing.T) {
	old := availableEnginesFn
	defer func() { availableEnginesFn = old }()
	availableEnginesFn = func(string) []settingsdata.EngineCandidate { return nil }
	_, err := resolveEngineTarget(`unix:///tmp/not-an-engine/docker.sock`)
	if err == nil || !strings.Contains(err.Error(), `不在本机可用引擎列表`) {
		t.Fatalf(`未知端点应拒绝，实际 err=%v`, err)
	}
}

func TestRootlessCreateWarnings(t *testing.T) {
	in := &ContainerCreateInput{
		Ports:      []ContainerCreatePort{{HostPort: `80`, ContainerPort: `80`}},
		Privileged: true,
		Mounts:     []ContainerCreateMount{{HostPath: `/etc`, ContainerPath: `/host-etc`}},
		MemoryMB:   512,
	}
	warnings := rootlessCreateWarnings(EngineTarget{Kind: `podman`, Owner: `testuser`}, in)
	if len(warnings) != 4 {
		t.Fatalf(`应给出 4 条预检提示，实际 %d：%+v`, len(warnings), warnings)
	}
	if got := rootlessCreateWarnings(EngineTarget{Kind: `podman`, Owner: `root`}, in); len(got) != 0 {
		t.Fatalf(`rootful Podman 不应提示，实际 %+v`, got)
	}
	if got := rootlessCreateWarnings(EngineTarget{Kind: `docker`, Owner: `root`}, in); len(got) != 0 {
		t.Fatalf(`Docker 不应提示，实际 %+v`, got)
	}
}
