// infra_clean_test.go 网络内置判定 + 网络 / 卷清理候选口径 + 提交归集单测。
//
// 回归点（2026-11-27）：卷列表已标「未使用」，点清理再扫一遍却是空候选。
// 根因是候选走引擎 dangling 过滤（引擎自己的引用计数可能残留），与列表按
// 容器挂载判定「未使用」不是同一口径。现在统一为挂载索引口径，且清理提交
// 不再回查候选（避免第三次扫描）。
//
// 回归点（2026-12-01）：网络清理弹窗把仍在承载运行容器的 go-dock_default
// 等网络列为候选。根因是 listCleanNetworks 只排除内置 / swarm 网络，从未
// 按容器接入关系过滤；现在与网络列表共用 buildInfraIndex 的同一口径。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

func TestIsPredefineNetwork(t *testing.T) {
	cases := []struct {
		desc    string
		name    string
		ingress bool
		scope   string
		want    bool
	}{
		{"bridge 为内置网络", "bridge", false, "local", true},
		{"host 为内置网络", "host", false, "local", true},
		{"none 为内置网络", "none", false, "local", true},
		{"内置网络名大小写不敏感", "Bridge", false, "local", true},
		{"ingress 网络不可清理", "ingress", true, "swarm", true},
		{"swarm 范围网络不可清理", "overlay-net", false, "swarm", true},
		{"自定义 bridge 网络可清理", "gopanel-net", false, "local", false},
		{"名称含 bridge 的自定义网络可清理", "my-bridge-net", false, "local", false},
	}
	for _, c := range cases {
		if got := isPredefineNetwork(c.name, c.ingress, c.scope); got != c.want {
			t.Errorf(`%s：isPredefineNetwork(%q, %v, %q) = %v，期望 %v`,
				c.desc, c.name, c.ingress, c.scope, got, c.want)
		}
	}
}

// TestListCleanVolumesByMountIndex 候选判定只看容器挂载：停止容器挂着的卷
// 不算候选，没人挂的卷才算；候选不扫 system df，也不带 dangling 过滤。
func TestListCleanVolumesByMountIndex(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/volumes`, http.StatusOK, volume.ListResponse{
		Volumes: []volume.Volume{
			{Name: `data`, Driver: `local`, Scope: `local`, Mountpoint: `/var/lib/docker/volumes/data/_data`},
			{Name: `cache`, Driver: `local`, Scope: `local`, Mountpoint: `/var/lib/docker/volumes/cache/_data`},
		},
	})
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{
		{ID: `c1`, Names: []string{`/stopped`}, State: `exited`,
			Mounts: []container.MountPoint{{Type: `volume`, Name: `data`, Destination: `/data`}}},
	})
	s := &Service{}

	rows, err := s.ListCleanInfra(CleanKindVolume)
	if err != nil {
		t.Fatalf("ListCleanInfra 不应报错: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("应只有 1 个候选（cache），实际 %d: %+v", len(rows), rows)
	}
	if strings.Compare(rows[0].ID, `cache`) != 0 || strings.Compare(rows[0].Name, `cache`) != 0 {
		t.Errorf("候选取错（停止容器挂载的 data 不该入选）: %+v", rows[0])
	}
	if strings.Compare(rows[0].Driver, `local`) != 0 || strings.Compare(rows[0].Scope, `local`) != 0 {
		t.Errorf("驱动 / 范围映射异常: %+v", rows[0])
	}
	if rows[0].SizeBytes != -1 {
		t.Errorf("候选不扫盘，大小应为 -1: %+v", rows[0])
	}

	// 不扫 system df：候选查询只该有卷列表与容器列表两次请求
	for _, r := range f.recorded() {
		if strings.Compare(r.Path, `/system/df`) == 0 {
			t.Errorf("候选查询不该再扫 system df（多一次全盘统计）")
		}
	}
	// 不把判定交给引擎的 dangling 过滤（残留引用时它会漏掉真正未使用的卷）
	for _, r := range f.recorded() {
		if strings.Contains(r.RawQuery, `dangling`) {
			t.Errorf("不该再用引擎 dangling 过滤: %s", r.RawQuery)
		}
	}
}

// TestListCleanVolumesFailsLoudly 容器列表取不到时直接报错，不降级成
// 「全部卷都是候选」——那会把在用卷摆上清理台。
func TestListCleanVolumesFailsLoudly(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/volumes`, http.StatusOK, volume.ListResponse{
		Volumes: []volume.Volume{{Name: `data`, Driver: `local`}},
	})
	f.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `container list failed`})
	s := &Service{}

	rows, err := s.ListCleanInfra(CleanKindVolume)
	if err == nil {
		t.Fatal("容器列表失败时应报错")
	}
	if rows != nil {
		t.Errorf("出错时不应返回候选，实际 %+v", rows)
	}
}

// TestListCleanNetworksSkipsUsedNetworks 清理候选必须按容器实际接入的网络
// 过滤：只枚举网络名会把 go-dock_default 这类仍在承载运行容器的网络摆上
// 清理台，用户点确认后才被引擎逐条拒绝。停止容器的端点已被 Docker 断开，
// 不应因此把网络排除在候选之外；内置与 swarm/ingress 网络继续排除。
func TestListCleanNetworksSkipsUsedNetworks(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/networks`, http.StatusOK, []network.Summary{
		{Network: network.Network{ID: `n-free`, Name: `free-net`, Driver: `bridge`, Scope: `local`}},
		{Network: network.Network{ID: `n-used`, Name: `used-net`, Driver: `bridge`, Scope: `local`}},
		{Network: network.Network{ID: `n-stopped`, Name: `stopped-net`, Driver: `bridge`, Scope: `local`}},
		{Network: network.Network{ID: `n-bridge`, Name: `bridge`, Driver: `bridge`, Scope: `local`}},
		{Network: network.Network{ID: `n-ingress`, Name: `ingress`, Driver: `overlay`, Scope: `swarm`, Ingress: true}},
	})
	f.handleJSON(`GET`, `/containers/json`, http.StatusOK, []container.Summary{
		{ID: `running`, State: `running`,
			NetworkSettings: &container.NetworkSettingsSummary{
				Networks: map[string]*network.EndpointSettings{`used-net`: {}},
			}},
		{ID: `stopped`, State: `exited`,
			NetworkSettings: &container.NetworkSettingsSummary{
				Networks: map[string]*network.EndpointSettings{`stopped-net`: {}},
			}},
	})
	s := &Service{}

	rows, err := s.ListCleanInfra(CleanKindNetwork)
	if err != nil {
		t.Fatalf("ListCleanInfra 不应报错: %v", err)
	}
	if len(rows) != 2 || strings.Compare(rows[0].Name, `free-net`) != 0 || strings.Compare(rows[1].Name, `stopped-net`) != 0 {
		t.Fatalf("候选应只剩 free-net / stopped-net，实际 %+v", rows)
	}
	for _, r := range rows {
		if strings.Compare(r.ID, `n-used`) == 0 || strings.Compare(r.Name, `used-net`) == 0 {
			t.Errorf("运行中容器接入的 used-net 不该成为候选: %+v", r)
		}
		if strings.Compare(r.Driver, `bridge`) != 0 || strings.Compare(r.Scope, `local`) != 0 || r.SizeBytes != -1 {
			t.Errorf("候选字段映射异常: %+v", r)
		}
	}
}

// TestListCleanNetworksFailsLoudly 容器列表取不到时直接报错，不降级成
// 「全部网络都是候选」——那会把在用网络摆上清理台。
func TestListCleanNetworksFailsLoudly(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`GET`, `/networks`, http.StatusOK, []network.Summary{
		{Network: network.Network{ID: `n-free`, Name: `free-net`, Driver: `bridge`, Scope: `local`}},
	})
	f.handleJSON(`GET`, `/containers/json`, http.StatusInternalServerError,
		map[string]string{`message`: `container list failed`})
	s := &Service{}

	rows, err := s.ListCleanInfra(CleanKindNetwork)
	if err == nil {
		t.Fatal("容器列表失败时应报错")
	}
	if rows != nil {
		t.Errorf("出错时不应返回候选，实际 %+v", rows)
	}
}

// TestResolveCleanInfraNoRescan 提交清理只做标识归一（去空白 / 去重），
// 不再回查候选（那等于用户点一次清理扫第三遍引擎）。
func TestResolveCleanInfraNoRescan(t *testing.T) {
	f := newFakeEngine(t)
	s := &Service{}

	items := s.resolveCleanInfra([]string{` cache `, ``, `cache`, `data`})
	if len(items) != 2 || strings.Compare(items[0].ID, `cache`) != 0 || strings.Compare(items[1].ID, `data`) != 0 {
		t.Errorf("标识归一异常: %+v", items)
	}
	if items[0].SizeBytes != -1 {
		t.Errorf("大小应为未知 -1: %+v", items[0])
	}
	if reqs := f.recorded(); len(reqs) != 0 {
		t.Errorf("提交归集不该访问引擎，实际请求 %d 次: %+v", len(reqs), reqs)
	}
}
