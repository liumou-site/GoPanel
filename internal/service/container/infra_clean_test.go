// infra_clean_test.go 网络内置判定 + 卷清理候选口径 + 提交归集单测。
//
// 回归点（2026-11-27）：卷列表已标「未使用」，点清理再扫一遍却是空候选。
// 根因是候选走引擎 dangling 过滤（引擎自己的引用计数可能残留），与列表按
// 容器挂载判定「未使用」不是同一口径。现在统一为挂载索引口径，且清理提交
// 不再回查候选（避免第三次扫描）。
package container

import (
	"net/http"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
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
	if rows[0].ID != `cache` || rows[0].Name != `cache` {
		t.Errorf("候选取错（停止容器挂载的 data 不该入选）: %+v", rows[0])
	}
	if rows[0].Driver != `local` || rows[0].Scope != `local` {
		t.Errorf("驱动 / 范围映射异常: %+v", rows[0])
	}
	if rows[0].SizeBytes != -1 {
		t.Errorf("候选不扫盘，大小应为 -1: %+v", rows[0])
	}

	// 不扫 system df：候选查询只该有卷列表与容器列表两次请求
	for _, r := range f.recorded() {
		if r.Path == `/system/df` {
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

// TestResolveCleanInfraNoRescan 提交清理只做标识归一（去空白 / 去重），
// 不再回查候选（那等于用户点一次清理扫第三遍引擎）。
func TestResolveCleanInfraNoRescan(t *testing.T) {
	f := newFakeEngine(t)
	s := &Service{}

	items := s.resolveCleanInfra([]string{` cache `, ``, `cache`, `data`})
	if len(items) != 2 || items[0].ID != `cache` || items[1].ID != `data` {
		t.Errorf("标识归一异常: %+v", items)
	}
	if items[0].SizeBytes != -1 {
		t.Errorf("大小应为未知 -1: %+v", items[0])
	}
	if reqs := f.recorded(); len(reqs) != 0 {
		t.Errorf("提交归集不该访问引擎，实际请求 %d 次: %+v", len(reqs), reqs)
	}
}
