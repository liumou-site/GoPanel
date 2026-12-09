// multi_endpoint_infra_test.go 网络 / 卷的多引擎聚合归属、筛选与降级。
package container

import (
	"net/http"
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

// TestListInfraAggregated 两个引擎的网络 / 卷都带归属；按 engine 只取对应引擎。
func TestListInfraAggregated(t *testing.T) {
	first := newFakeEngine(t)
	second := newFakeEngineNoLeakCheck(t)
	for _, f := range []*fakeEngine{first, second} {
		f.handleJSON(`GET`, `/networks`, http.StatusOK, []network.Summary{
			{Network: network.Network{ID: `n1`, Name: `app-net`, Driver: `bridge`, Scope: `local`}},
		})
		f.handleJSON(`GET`, `/volumes`, http.StatusOK, volume.ListResponse{
			Volumes: []volume.Volume{{Name: `data`, Driver: `local`}},
		})
		f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{})
	}
	firstEndpoint := `unix://` + first.sock
	secondEndpoint := `unix://` + second.sock
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: firstEndpoint, Kind: `docker`, Owner: `root`},
		{Endpoint: secondEndpoint, Kind: `podman`, Owner: `tester`},
	})()
	oldEngines := availableEnginesFn
	defer func() { availableEnginesFn = oldEngines }()
	availableEnginesFn = func(string) []settingsdata.EngineCandidate {
		return []settingsdata.EngineCandidate{
			{Kind: settingsdata.KindDocker, Endpoint: firstEndpoint, Exists: true, Accessible: true},
			{Kind: settingsdata.KindPodman, Endpoint: secondEndpoint, Exists: true, Accessible: true},
		}
	}
	s := &Service{}

	nets, degraded, err := s.ListNetworksAggregated(``, ``)
	if err != nil || len(degraded) != 0 || len(nets) != 2 {
		t.Fatalf(`网络聚合失败: nets=%d degraded=%d err=%v`, len(nets), len(degraded), err)
	}
	if strings.Compare(nets[0].Engine, `docker`) != 0 || strings.Compare(nets[0].Endpoint, firstEndpoint) != 0 ||
		strings.Compare(nets[1].Engine, `podman`) != 0 || strings.Compare(nets[1].Endpoint, secondEndpoint) != 0 {
		t.Fatalf(`网络归属错误: %+v`, nets)
	}
	vols, _, err := s.ListVolumesAggregated(``, ``)
	if err != nil || len(vols) != 2 {
		t.Fatalf(`卷聚合失败: vols=%d err=%v`, len(vols), err)
	}
	if strings.Compare(vols[1].Engine, `podman`) != 0 || strings.Compare(vols[1].Owner, `tester`) != 0 {
		t.Fatalf(`卷归属错误: %+v`, vols[1])
	}

	nets, _, err = s.ListNetworksAggregated(``, `podman`)
	if err != nil || len(nets) != 1 || strings.Compare(nets[0].Endpoint, secondEndpoint) != 0 {
		t.Fatalf(`按引擎筛选网络失败: nets=%+v err=%v`, nets, err)
	}
	// 指定端点时只查该引擎，供创建容器弹窗按目标端点加载。
	nets, _, err = s.ListNetworksAggregated(firstEndpoint, ``)
	if err != nil || len(nets) != 1 || strings.Compare(nets[0].Endpoint, firstEndpoint) != 0 {
		t.Fatalf(`按端点查询网络失败: nets=%+v err=%v`, nets, err)
	}
}

// TestListInfraAggregatedDegraded 单个引擎不可用只降级，不丢掉其它引擎的数据。
func TestListInfraAggregatedDegraded(t *testing.T) {
	first := newFakeEngine(t)
	second := newFakeEngineNoLeakCheck(t)
	first.handleJSON(`GET`, `/networks`, http.StatusOK, []network.Summary{
		{Network: network.Network{ID: `n1`, Name: `app-net`}},
	})
	second.handleJSON(`GET`, `/networks`, http.StatusInternalServerError,
		map[string]string{`message`: `engine down`})
	defer SetContainerTargetsForTest([]RuntimeTarget{
		{Endpoint: `unix://` + first.sock, Kind: `docker`, Owner: `root`},
		{Endpoint: `unix://` + second.sock, Kind: `kiri`, Owner: `root`},
	})()
	rows, degraded, err := (&Service{}).ListNetworksAggregated(``, ``)
	if err != nil || len(rows) != 1 || len(degraded) != 1 {
		t.Fatalf(`降级失败: rows=%d degraded=%d err=%v`, len(rows), len(degraded), err)
	}
	if strings.Compare(degraded[0].Kind, `kiri`) != 0 || strings.Compare(rows[0].Engine, `docker`) != 0 {
		t.Fatalf(`降级归属错误: degraded=%+v rows=%+v`, degraded, rows)
	}
}
