// daemon_status_test.go 配置项「配置值 / 实际生效值」比对逻辑单测。
//
// 只测纯函数（不触达引擎 / 文件系统）：状态判定的口径与两个值的呈现是本次
// 改动的核心，必须能被无 Docker 环境覆盖。
package container

import (
	"strings"
	"testing"

	daemondata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

// TestBoolItem 校验布尔项比对：一致为生效，不一致为待重启。
func TestBoolItem(t *testing.T) {
	cases := []struct {
		name             string
		configured, live bool
		want             string
	}{
		{name: `开且生效`, configured: true, live: true, want: StatusActive},
		{name: `关且生效`, configured: false, live: false, want: StatusActive},
		{name: `开了没生效`, configured: true, live: false, want: StatusPendingRestart},
		{name: `关了没生效`, configured: false, live: true, want: StatusPendingRestart},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := boolItem(daemondata.BoolItemParams{
				Key: `live-restore`, Label: labelLiveRestore,
				Configured: tc.configured, Runtime: tc.live, Note: `说明`,
			})
			if strings.Compare(it.Status, tc.want) != 0 {
				t.Fatalf("Status=%q，期望 %q（%+v）", it.Status, tc.want, it)
			}
			if strings.Compare(it.Note, ``) == 0 {
				t.Fatalf("状态说明不应为空: %+v", it)
			}
			if strings.Compare(it.Configured, ``) == 0 || strings.Compare(it.Runtime, ``) == 0 {
				t.Fatalf("配置值与实际值都必须给出: %+v", it)
			}
		})
	}
}

// TestBoolItemNoteOnMismatch 待重启时说明里要给出「重启后生效」的指引。
func TestBoolItemNoteOnMismatch(t *testing.T) {
	it := boolItem(daemondata.BoolItemParams{
		Key: `live-restore`, Label: labelLiveRestore, Configured: true, Note: `保留容器`,
	})
	if !contains(it.Note, `重启`) {
		t.Fatalf("待重启状态应提示重启: %q", it.Note)
	}
}

// TestCgroupItem 校验 cgroup 驱动比对，含「未配置跟随默认」这一分支。
func TestCgroupItem(t *testing.T) {
	cases := []struct {
		name         string
		cfg          string
		runtime      string
		want         string
		wantNotePart string
	}{
		{name: `未配置跟随默认`, cfg: ``, runtime: `cgroupfs`, want: StatusActive, wantNotePart: `cgroupfs`},
		{name: `一致`, cfg: `systemd`, runtime: `systemd`, want: StatusActive},
		{name: `不一致`, cfg: `systemd`, runtime: `cgroupfs`, want: StatusPendingRestart, wantNotePart: `systemd`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := cgroupItem(&DaemonConfig{CgroupDriver: tc.cfg}, daemonRuntimeFacts{
				available: true, cgroupDriver: tc.runtime,
			})
			if strings.Compare(it.Status, tc.want) != 0 {
				t.Fatalf("Status=%q，期望 %q（%+v）", it.Status, tc.want, it)
			}
			if strings.Compare(tc.wantNotePart, ``) != 0 && !contains(it.Note, tc.wantNotePart) {
				t.Fatalf("说明里应包含 %q: %q", tc.wantNotePart, it.Note)
			}
		})
	}
}

// TestDataRootItem 校验数据根目录比对。
func TestDataRootItem(t *testing.T) {
	cases := []struct {
		name    string
		cfg     string
		runtime string
		want    string
	}{
		{name: `未配置`, cfg: ``, runtime: `/var/lib/docker`, want: StatusActive},
		{name: `一致`, cfg: `/data/docker`, runtime: `/data/docker`, want: StatusActive},
		{name: `结尾斜杠视为一致`, cfg: `/data/docker/`, runtime: `/data/docker`, want: StatusActive},
		{name: `不一致`, cfg: `/data/docker`, runtime: `/var/lib/docker`, want: StatusPendingRestart},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := dataRootItem(&DaemonConfig{DataRoot: tc.cfg}, daemonRuntimeFacts{
				available: true, dataRoot: tc.runtime,
			})
			if strings.Compare(it.Status, tc.want) != 0 {
				t.Fatalf("Status=%q，期望 %q（%+v）", it.Status, tc.want, it)
			}
		})
	}
}

// TestStorageDriverItem 存储驱动比对：未配置时把引擎实际选中的驱动显示出来。
func TestStorageDriverItem(t *testing.T) {
	facts := daemonRuntimeFacts{available: true, storageDriver: `overlay2`}
	idle := storageDriverItem(&DaemonConfig{}, facts)
	if strings.Compare(idle.Configured, `（未配置）`) != 0 || strings.Compare(idle.Runtime, `overlay2`) != 0 {
		t.Fatalf("未配置时应展示引擎实际值: %+v", idle)
	}
	if strings.Compare(idle.Status, StatusActive) != 0 {
		t.Fatalf("未配置不算不一致: %+v", idle)
	}
	changed := storageDriverItem(&DaemonConfig{StorageDriver: `btrfs`}, facts)
	if strings.Compare(changed.Status, StatusPendingRestart) != 0 {
		t.Fatalf("配置与运行时不同应待重启: %+v", changed)
	}
}

// TestRegistryMirrorsItem 镜像加速按集合比对（顺序不同不算未生效）。
func TestRegistryMirrorsItem(t *testing.T) {
	facts := daemonRuntimeFacts{
		available:      true,
		registryMirror: []string{`https://b.example`, `https://a.example`},
	}
	same := registryMirrorsItem(&DaemonConfig{
		RegistryMirrors: []string{`https://a.example`, `https://b.example`},
	}, facts)
	if strings.Compare(same.Status, StatusActive) != 0 {
		t.Fatalf("同集合不同顺序应视为生效: %+v", same)
	}
	diff := registryMirrorsItem(&DaemonConfig{RegistryMirrors: []string{`https://c.example`}}, facts)
	if strings.Compare(diff.Status, StatusPendingRestart) != 0 {
		t.Fatalf("集合不同应待重启: %+v", diff)
	}
	idle := registryMirrorsItem(&DaemonConfig{}, daemonRuntimeFacts{available: true})
	if strings.Compare(idle.Status, StatusActive) != 0 || !contains(idle.Note, `registry-1.docker.io`) {
		t.Fatalf("未配置时应说明走官方地址: %+v", idle)
	}
}

// TestAddressPoolItem 地址池与 bip 的比对：bip 优先，未配置显示运行时网关。
func TestAddressPoolItem(t *testing.T) {
	facts := daemonRuntimeFacts{available: true, bip: `172.17.0.1`}
	same := addressPoolItem(&DaemonConfig{BIP: `172.17.0.1/16`}, facts)
	if strings.Compare(same.Status, StatusActive) != 0 {
		t.Fatalf("网关一致应视为生效: %+v", same)
	}
	diff := addressPoolItem(&DaemonConfig{BIP: `172.18.0.1/16`}, facts)
	if strings.Compare(diff.Status, StatusPendingRestart) != 0 {
		t.Fatalf("网关不同应待重启: %+v", diff)
	}
	pool := addressPoolItem(&DaemonConfig{DefaultAddressPool: `10.20.0.0/16`, DefaultAddressPoolSize: 24},
		daemonRuntimeFacts{available: true, addressPools: []string{`10.20.0.0/16,24`}})
	if strings.Compare(pool.Status, StatusActive) != 0 {
		t.Fatalf("地址池一致应视为生效: %+v", pool)
	}
}

// TestULimitsAndLogOptsItem 引擎不上报的两项：如实说明，不假装知道实际值。
func TestULimitsAndLogOptsItem(t *testing.T) {
	limits := ulimitsItem(&DaemonConfig{DefaultULimits: map[string]string{`nofile`: `1024/65535`}})
	if strings.Compare(limits.Configured, `nofile=1024/65535`) != 0 {
		t.Fatalf("配置值应展开展示: %+v", limits)
	}
	if strings.Compare(limits.Runtime, ``) == 0 {
		t.Fatalf("实际值应明确标注「引擎不上报」: %+v", limits)
	}
	logs := logOptsItem(&DaemonConfig{LogMaxSize: `10m`, LogMaxFile: 3},
		daemonRuntimeFacts{available: true, logDriver: `json-file`})
	if !contains(logs.Configured, `max-size=10m`) || !contains(logs.Runtime, `json-file`) {
		t.Fatalf("日志项应同时给出配置值与运行时驱动: %+v", logs)
	}
}

// TestBuildDaemonStatusItemsNilConfig 配置读不到时全部 unknown，不臆断生效。
func TestBuildDaemonStatusItemsNilConfig(t *testing.T) {
	items := buildDaemonStatusItems(nil, daemonRuntimeFacts{})
	if len(items) == 0 {
		t.Fatal("应返回占位状态项")
	}
	for _, it := range items {
		if strings.Compare(it.Status, StatusUnknown) != 0 {
			t.Fatalf("配置不可读时应为 unknown: %+v", it)
		}
	}
}

// TestBuildDaemonStatusItemsUnavailable 引擎不可用时保留配置值、清空实际值。
func TestBuildDaemonStatusItemsUnavailable(t *testing.T) {
	items := buildDaemonStatusItems(&DaemonConfig{Iptables: false}, daemonRuntimeFacts{})
	for _, it := range items {
		if strings.Compare(it.Status, StatusUnknown) != 0 {
			t.Fatalf("引擎不可用时应为 unknown: %+v", it)
		}
		if strings.Compare(it.Key, `iptables`) == 0 && strings.Compare(it.Configured, `关`) != 0 {
			t.Fatalf("配置值应保留以便对照: %+v", it)
		}
	}
}

// TestBuildDaemonStatusItemsCoversKeys 汇总项应覆盖全部可编辑配置字段。
func TestBuildDaemonStatusItemsCoversKeys(t *testing.T) {
	items := buildDaemonStatusItems(&DaemonConfig{}, daemonRuntimeFacts{
		available: true, cgroupDriver: `systemd`, dataRoot: `/var/lib/docker`,
		storageDriver: `overlay2`, logDriver: `json-file`,
	})
	keys := map[string]bool{}
	for _, it := range items {
		keys[it.Key] = true
		if strings.Compare(it.Label, ``) == 0 {
			t.Fatalf("每项都要有中文名，前端不再维护对照表: %+v", it)
		}
	}
	want := []string{
		`registry-mirrors`, `cgroup-driver`, `live-restore`, `iptables`, `ipv6`,
		`experimental`, `storage-driver`, `data-root`, `default-address-pool`,
		`default-ulimits`, `log-opts`,
	}
	for _, key := range want {
		if !keys[key] {
			t.Fatalf("缺少配置项 %q（实际 %v）", key, keys)
		}
	}
}
