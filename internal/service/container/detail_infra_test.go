package container

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"
)

// sampleNetworkInspect 构造字段覆盖较全的网络 inspect 结果。
func sampleNetworkInspect() *network.Inspect {
	return &network.Inspect{
		Network: network.Network{
			ID:         "netid1234567890",
			Name:       "gopanel-net",
			Driver:     "bridge",
			Scope:      "local",
			Created:    time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC),
			EnableIPv4: true,
			EnableIPv6: false,
			Internal:   true,
			Attachable: true,
			IPAM: network.IPAM{
				Driver:  "default",
				Options: map[string]string{"foo": "bar"},
				Config: []network.IPAMConfig{{
					Subnet:  netip.MustParsePrefix("172.20.0.0/16"),
					IPRange: netip.MustParsePrefix("172.20.1.0/24"),
					Gateway: netip.MustParseAddr("172.20.0.1"),
				}},
			},
			Options: map[string]string{"com.docker.network.bridge.name": "br-gp"},
			Labels:  map[string]string{"app": "web", "env": "prod"},
		},
		Containers: map[string]network.EndpointResource{
			"cid-bbb": {
				Name:        "web-2",
				EndpointID:  "ep2",
				MacAddress:  network.HardwareAddr{0x02, 0x42, 0xac, 0x14, 0x00, 0x03},
				IPv4Address: netip.MustParsePrefix("172.20.0.3/16"),
			},
			"cid-aaa": {
				Name:        "web-1",
				EndpointID:  "ep1",
				MacAddress:  network.HardwareAddr{0x02, 0x42, 0xac, 0x14, 0x00, 0x02},
				IPv4Address: netip.MustParsePrefix("172.20.0.2/16"),
			},
		},
		Status: &network.Status{IPAM: network.IPAMStatus{Subnets: network.SubnetStatuses{
			netip.MustParsePrefix("172.20.0.0/16"): network.SubnetStatus{IPsInUse: 2, DynamicIPsAvailable: 65532},
		}}},
	}
}

func TestBuildNetworkDetail(t *testing.T) {
	d := buildNetworkDetail(sampleNetworkInspect())
	if strings.Compare(d.ID, "netid1234567890") != 0 || strings.Compare(d.Name, "gopanel-net") != 0 || strings.Compare(d.Driver, "bridge") != 0 || strings.Compare(d.Scope, "local") != 0 {
		t.Fatalf(`网络标识字段错误: %+v`, d)
	}
	if strings.Compare(d.Created, "2026-10-03T08:00:00Z") != 0 {
		t.Fatalf(`创建时间错误: %s`, d.Created)
	}
	if !d.IPv4 || d.IPv6 || !d.Internal || !d.Attachable {
		t.Fatalf(`布尔开关错误: %+v`, d)
	}
	if strings.Compare(d.IPAMDriver, "default") != 0 || len(d.Subnets) != 1 {
		t.Fatalf(`IPAM 字段错误: %+v`, d)
	}
	if strings.Compare(d.Subnets[0].Subnet, "172.20.0.0/16") != 0 || strings.Compare(d.Subnets[0].IPRange, "172.20.1.0/24") != 0 ||
		strings.Compare(d.Subnets[0].Gateway, "172.20.0.1") != 0 {
		t.Fatalf(`子网字段错误: %+v`, d.Subnets[0])
	}
	if len(d.Labels) != 2 || strings.Compare(d.Labels[0], "app=web") != 0 || strings.Compare(d.Labels[1], "env=prod") != 0 {
		t.Fatalf(`标签未排序输出: %v`, d.Labels)
	}
	if len(d.Options) != 1 || strings.Compare(d.Options[0], "com.docker.network.bridge.name=br-gp") != 0 {
		t.Fatalf(`驱动选项错误: %v`, d.Options)
	}
	if len(d.IPAMOptions) != 1 || strings.Compare(d.IPAMOptions[0], "foo=bar") != 0 {
		t.Fatalf(`IPAM 选项错误: %v`, d.IPAMOptions)
	}
	// 容器端点按容器 ID 排序，map 键回填为 ID，MAC 归一为冒号分隔文本
	if len(d.Containers) != 2 {
		t.Fatalf(`容器端点数量错误: %+v`, d.Containers)
	}
	if strings.Compare(d.Containers[0].ID, "cid-aaa") != 0 || strings.Compare(d.Containers[0].Name, "web-1") != 0 ||
		strings.Compare(d.Containers[0].IPv4Address, "172.20.0.2/16") != 0 ||
		strings.Compare(d.Containers[0].MacAddress, "02:42:ac:14:00:02") != 0 {
		t.Fatalf(`容器端点字段错误: %+v`, d.Containers[0])
	}
	if strings.Compare(d.Containers[1].Name, "web-2") != 0 || strings.Compare(d.Containers[1].IPv6Address, ``) != 0 {
		t.Fatalf(`未分配 IPv6 应为空串: %+v`, d.Containers[1])
	}
	if len(d.SubnetStats) != 1 || strings.Compare(d.SubnetStats[0].Subnet, "172.20.0.0/16") != 0 ||
		d.SubnetStats[0].IPsInUse != 2 || d.SubnetStats[0].DynamicIPsAvailable != 65532 {
		t.Fatalf(`子网状态错误: %+v`, d.SubnetStats)
	}
}

func TestBuildNetworkDetailNil(t *testing.T) {
	d := buildNetworkDetail(nil)
	if d == nil || strings.Compare(d.ID, ``) != 0 {
		t.Fatalf(`nil 输入应返回空详情: %+v`, d)
	}
	if d.Subnets == nil || d.Containers == nil || d.SubnetStats == nil {
		t.Fatalf(`nil 输入应返回空切片而非 nil: %+v`, d)
	}
}

func TestBuildSubnetStatsNoStatus(t *testing.T) {
	if got := buildSubnetStats(nil); len(got) != 0 {
		t.Fatalf(`无状态应返回空列表: %+v`, got)
	}
}

func TestBuildVolumeDetail(t *testing.T) {
	d := buildVolumeDetail(&volume.Volume{
		Name:       "web-data",
		Driver:     "local",
		Scope:      "local",
		Mountpoint: "/var/lib/docker/volumes/web-data/_data",
		CreatedAt:  "2026-10-03T09:15:00Z",
		Labels:     map[string]string{"keep": "yes"},
		Options:    map[string]string{"type": "tmpfs", "o": "size=100m"},
		Status:     map[string]any{"state": "ready", "copies": 2},
	})
	if strings.Compare(d.Name, "web-data") != 0 || strings.Compare(d.Driver, "local") != 0 || strings.Compare(d.Scope, "local") != 0 {
		t.Fatalf(`卷标识字段错误: %+v`, d)
	}
	if strings.Compare(d.Mountpoint, "/var/lib/docker/volumes/web-data/_data") != 0 || strings.Compare(d.CreatedAt, "2026-10-03T09:15:00Z") != 0 {
		t.Fatalf(`挂载点/创建时间错误: %+v`, d)
	}
	if len(d.Options) != 2 || strings.Compare(d.Options[0], "o=size=100m") != 0 || strings.Compare(d.Options[1], "type=tmpfs") != 0 {
		t.Fatalf(`驱动选项未排序输出: %v`, d.Options)
	}
	// Status 的值是 any，非字符串走 fmt.Sprint，键仍排序
	if len(d.Status) != 2 || strings.Compare(d.Status[0], "copies=2") != 0 || strings.Compare(d.Status[1], "state=ready") != 0 {
		t.Fatalf(`驱动状态错误: %v`, d.Status)
	}
	// inspect 不带用量，初始为「未知」
	if d.RefCount != -1 || d.Size != -1 {
		t.Fatalf(`未统计用量应为 -1: %d / %d`, d.RefCount, d.Size)
	}
}

func TestBuildVolumeDetailNil(t *testing.T) {
	d := buildVolumeDetail(nil)
	if d == nil || strings.Compare(d.Name, ``) != 0 || d.RefCount != -1 {
		t.Fatalf(`nil 输入应返回空详情（用量未知）: %+v`, d)
	}
}

func TestApplyVolumeUsage(t *testing.T) {
	d := buildVolumeDetail(&volume.Volume{Name: "web-data"})
	items := []volume.Volume{
		{Name: "other", UsageData: &volume.UsageData{RefCount: 9, Size: 99}},
		{Name: "web-data", UsageData: nil}, // 有同名但无用量：不覆盖
	}
	applyVolumeUsage(d, items)
	if d.RefCount != -1 || d.Size != -1 {
		t.Fatalf(`用量缺失时不应覆盖: %d / %d`, d.RefCount, d.Size)
	}
	applyVolumeUsage(d, []volume.Volume{
		{Name: "web-data", UsageData: &volume.UsageData{RefCount: 3, Size: 4096}},
	})
	if d.RefCount != 3 || d.Size != 4096 {
		t.Fatalf(`用量未回填: %d / %d`, d.RefCount, d.Size)
	}
	// 未命中同名卷时保持原值；nil 详情不 panic
	applyVolumeUsage(d, []volume.Volume{{Name: "nope", UsageData: &volume.UsageData{RefCount: 1}}})
	if d.RefCount != 3 || d.Size != 4096 {
		t.Fatalf(`未命中同名卷不应改动: %d / %d`, d.RefCount, d.Size)
	}
	applyVolumeUsage(nil, items)
}
