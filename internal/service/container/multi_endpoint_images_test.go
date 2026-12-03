// multi_endpoint_images_test.go 多引擎镜像列表聚合与引擎筛选。
package container

import (
	"net/http"
	"testing"

	"github.com/moby/moby/api/types/image"
)

func imageFixture(prefix string) []image.Summary {
	return []image.Summary{
		{ID: `sha256:` + prefix + `01`, RepoTags: []string{`nginx:latest`}, Size: 1024, Created: 1710000000},
		{ID: `sha256:` + prefix + `02`, RepoTags: []string{`redis:7`}, Size: 2048, Created: 1710000001},
	}
}

func TestListImagesAggregated(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/images/json`, http.StatusOK, imageFixture(`a`))
	second := newFakeEngineNoLeakCheck(t)
	second.handleJSON(`GET`, `/images/json`, http.StatusOK, []image.Summary{
		{ID: `sha256:b03`, RepoTags: []string{`busybox:latest`}, Size: 512, Created: 1710000002},
	})

	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + second.sock, Kind: `podman`, Owner: `testuser`},
	})()

	rows, err := (&Service{}).ListImagesAggregated(``, ``, ``, ``)
	if err != nil {
		t.Fatalf("聚合镜像列表不应报错: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("应合并 2+1 个镜像，实际 %d（%+v）", len(rows), rows)
	}
	for i := 0; i < 2; i++ {
		if rows[i].Engine != `docker` || rows[i].Owner != `root` || rows[i].Endpoint == `` {
			t.Errorf("默认引擎镜像归属异常: %+v", rows[i])
		}
	}
	last := rows[2]
	if last.ID != `sha256:b03` || last.Engine != `podman` || last.Owner != `testuser` || last.Endpoint == `` {
		t.Errorf("用户引擎镜像归属异常: %+v", last)
	}

	filtered, err := (&Service{}).ListImagesAggregated(``, ``, ``, `podman`)
	if err != nil || len(filtered) != 1 || filtered[0].Engine != `podman` {
		t.Errorf("按引擎筛选异常: %v %+v", err, filtered)
	}
}

func TestListImagesAggregatedEngineFilterNoMatch(t *testing.T) {
	first := newFakeEngine(t)
	first.handleJSON(`GET`, `/images/json`, http.StatusOK, imageFixture(`a`))
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
	})()

	rows, err := (&Service{}).ListImagesAggregated(``, ``, ``, `podman`)
	if err != nil {
		t.Fatalf("无匹配引擎时不应报错: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("无匹配引擎时应返回空列表，实际 %+v", rows)
	}
}

func TestFilterRuntimeTargetsByVisibleEngines(t *testing.T) {
	targets := []RuntimeTarget{
		{Endpoint: `unix:///docker.sock`, Kind: `docker`},
		{Endpoint: `unix:///kiri.sock`, Kind: `kiri`},
		{Endpoint: `unix:///podman.sock`, Kind: `podman`},
	}
	got := filterRuntimeTargetsByVisible(targets, []string{`kiri`, `podman`})
	if len(got) != 2 || got[0].Kind != `kiri` || got[1].Kind != `podman` {
		t.Errorf("默认显示引擎筛选异常: %+v", got)
	}
	if got := filterRuntimeTargetsByVisible(targets, nil); len(got) != 3 {
		t.Errorf("空集合应展示全部: %+v", got)
	}
}

func TestFilterRuntimeTargetsByExplicitEngine(t *testing.T) {
	targets := []RuntimeTarget{
		{Endpoint: `unix:///docker.sock`, Kind: `docker`},
		{Endpoint: `unix:///podman.sock`, Kind: `podman`},
		{Endpoint: `unix:///podman2.sock`, Kind: `podman`},
	}
	got := filterRuntimeTargetsForDisplay(targets, `podman`)
	if len(got) != 2 || got[0].Endpoint != `unix:///podman.sock` {
		t.Errorf("显式引擎筛选异常: %+v", got)
	}
	if got := filterRuntimeTargetsForDisplay(targets, `kiri`); len(got) != 0 {
		t.Errorf("不存在的引擎应返回空端点集合: %+v", got)
	}
}
