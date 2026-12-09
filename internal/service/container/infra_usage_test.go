package container

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

// sampleContainerIndex 构造覆盖多网络、卷挂载与绑定挂载的容器摘要。
func sampleContainerIndex() []container.Summary {
	return []container.Summary{
		{
			ID:    "c1",
			Names: []string{`/web-1`},
			State: `running`,
			NetworkSettings: &container.NetworkSettingsSummary{
				Networks: map[string]*network.EndpointSettings{
					"app_net": {},
					"bridge":  {},
				},
			},
			Mounts: []container.MountPoint{
				{Type: mount.TypeVolume, Name: "data", Destination: "/data", RW: true},
				{Type: mount.TypeBind, Destination: "/etc/hosts", RW: false},
			},
		},
		{
			ID:    "c2",
			Names: []string{`/db-1`},
			State: `exited`,
			NetworkSettings: &container.NetworkSettingsSummary{
				Networks: map[string]*network.EndpointSettings{"app_net": {}},
			},
			Mounts: []container.MountPoint{
				{Type: mount.TypeVolume, Name: "data", Destination: "/var/lib/db", RW: false},
			},
		},
		{ID: "c3"},
	}
}

func TestBuildInfraIndex(t *testing.T) {
	idx := buildInfraIndex(sampleContainerIndex())
	if !idx.loaded {
		t.Fatal(`容器枚举成功时索引应标记为可用`)
	}
	// 网络只统计运行中容器（停止后端点已断开），卷引用则包含已停止容器
	if idx.networkCounts["app_net"] != 1 || idx.networkCounts["bridge"] != 1 {
		t.Fatalf(`网络接入容器数错误: %+v`, idx.networkCounts)
	}
	refs := idx.volumeRefs["data"]
	if len(refs) != 2 {
		t.Fatalf(`卷引用容器数错误: %+v`, refs)
	}
	// 按容器名排序，便于详情表稳定展示
	if strings.Compare(refs[0].Name, `db-1`) != 0 || strings.Compare(refs[1].Name, `web-1`) != 0 {
		t.Fatalf(`引用容器未按名称排序: %+v`, refs)
	}
	if strings.Compare(refs[0].ID, "c2") != 0 || strings.Compare(refs[0].Destination, "/var/lib/db") != 0 || !refs[0].ReadOnly {
		t.Fatalf(`只读挂载识别错误: %+v`, refs[0])
	}
	if refs[1].ReadOnly || strings.Compare(refs[1].State, `running`) != 0 {
		t.Fatalf(`读写挂载 / 状态识别错误: %+v`, refs[1])
	}
}

func TestBuildInfraIndexEmpty(t *testing.T) {
	idx := emptyInfraIndex()
	if idx.loaded {
		t.Fatal(`空索引不应标记为可用`)
	}
	if len(idx.networkCounts) != 0 || len(idx.volumeRefs) != 0 {
		t.Fatalf(`空索引应无数据: %+v`, idx)
	}
}

func TestBuildVolumeItem(t *testing.T) {
	idx := buildInfraIndex(sampleContainerIndex())
	v := &volume.Volume{
		Name:       "data",
		Driver:     "local",
		Mountpoint: "/var/lib/docker/volumes/data/_data",
		CreatedAt:  "2026-11-01T10:00:00Z",
		Labels:     map[string]string{"env": "prod"},
	}
	item := buildVolumeItem(v, idx, map[string]VolumeUsage{"data": {RefCount: 2, Size: 2048}})
	if item.SizeBytes != 2048 || item.RefCount != 2 || !item.InUse {
		t.Fatalf(`用量命中时字段错误: %+v`, item)
	}
	if len(item.Labels) != 1 || strings.Compare(item.Labels[0], "env=prod") != 0 {
		t.Fatalf(`标签渲染错误: %+v`, item.Labels)
	}

	// system df 取不到用量：空间停在 -1，引用数由容器列表兜底
	item = buildVolumeItem(&volume.Volume{Name: "data"}, idx, map[string]VolumeUsage{})
	if item.SizeBytes != statUnknown || item.RefCount != 2 || !item.InUse {
		t.Fatalf(`用量缺失时降级错误: %+v`, item)
	}

	// 容器列表也不可用：使用状态只能依赖 system df 的引用数
	item = buildVolumeItem(&volume.Volume{Name: "data"}, emptyInfraIndex(),
		map[string]VolumeUsage{"data": {RefCount: 0, Size: 0}})
	if item.InUse || item.SizeBytes != 0 || item.RefCount != 0 {
		t.Fatalf(`统计不可用时的推断错误: %+v`, item)
	}
}

func TestBuildNetworkItem(t *testing.T) {
	idx := buildInfraIndex(sampleContainerIndex())
	ns := &network.Summary{Network: network.Network{
		ID:         "n1",
		Name:       "app_net",
		Driver:     "bridge",
		Scope:      "local",
		Created:    time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC),
		EnableIPv4: true,
		EnableIPv6: true,
		Internal:   true,
		Attachable: true,
		IPAM: network.IPAM{Config: []network.IPAMConfig{{
			Subnet: netip.MustParsePrefix("172.28.0.0/16"),
		}}},
	}}
	item := buildNetworkItem(ns, idx)
	if item.ContainerCount != 1 || item.Builtin {
		t.Fatalf(`接入容器数 / 内置标识错误: %+v`, item)
	}
	if !item.IPv4 || !item.IPv6 || !item.Internal || !item.Attachable {
		t.Fatalf(`网络开关字段错误: %+v`, item)
	}
	if len(item.Subnets) != 1 || strings.Compare(item.Subnets[0], "172.28.0.0/16") != 0 {
		t.Fatalf(`子网提取错误: %+v`, item.Subnets)
	}
	if strings.Compare(item.Created, "2026-11-01T10:00:00Z") != 0 {
		t.Fatalf(`创建时间格式化错误: %s`, item.Created)
	}

	// 统计不可用：容器数停在 -1；内置网络按名称识别
	item = buildNetworkItem(&network.Summary{Network: network.Network{Name: "bridge"}}, emptyInfraIndex())
	if item.ContainerCount != statUnknown || !item.Builtin {
		t.Fatalf(`统计不可用时的网络项错误: %+v`, item)
	}
}

func TestIsBuiltinNetwork(t *testing.T) {
	for _, name := range []string{"bridge", "host", "none", "HOST"} {
		if !isBuiltinNetwork(name) {
			t.Fatalf(`%s 应判定为内置网络`, name)
		}
	}
	for _, name := range []string{"app_net", "gopanel-net", ""} {
		if isBuiltinNetwork(name) {
			t.Fatalf(`%s 不应判定为内置网络`, name)
		}
	}
}
