// daemon_status_test.go 配置项「实际生效状态」比对逻辑单测。
//
// 只测纯函数（不触达引擎 / 文件系统）：状态判定的口径是本次改动的核心，
// 必须能被无 Docker 环境覆盖。
package docker

import "testing"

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
			it := boolItem(`live-restore`, tc.configured, tc.live, `说明`)
			if it.Status != tc.want {
				t.Fatalf("Status=%q，期望 %q（%+v）", it.Status, tc.want, it)
			}
			if it.Note == `` {
				t.Fatalf("状态说明不应为空: %+v", it)
			}
		})
	}
}

// TestBoolItemNoteOnMismatch 待重启时说明里要给出「重启后生效」的指引。
func TestBoolItemNoteOnMismatch(t *testing.T) {
	it := boolItem(`live-restore`, true, false, `保留容器`)
	if !contains(it.Note, `重启`) {
		t.Fatalf("待重启状态应提示重启: %q", it.Note)
	}
}

// TestCgroupStatusItem 校验 cgroup 驱动比对，含「未配置跟随默认」这一分支。
func TestCgroupStatusItem(t *testing.T) {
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
			it := cgroupStatusItem(&DaemonConfig{CgroupDriver: tc.cfg}, &DaemonStatus{CgroupDriver: tc.runtime})
			if it.Status != tc.want {
				t.Fatalf("Status=%q，期望 %q（%+v）", it.Status, tc.want, it)
			}
			if tc.wantNotePart != `` && !contains(it.Note, tc.wantNotePart) {
				t.Fatalf("说明里应包含 %q: %q", tc.wantNotePart, it.Note)
			}
		})
	}
}

// TestDataRootStatusItem 校验数据根目录比对。
func TestDataRootStatusItem(t *testing.T) {
	cases := []struct {
		name    string
		cfg     string
		runtime string
		want    string
	}{
		{name: `未配置`, cfg: ``, runtime: `/var/lib/docker`, want: StatusActive},
		{name: `一致`, cfg: `/data/docker`, runtime: `/data/docker`, want: StatusActive},
		{name: `不一致`, cfg: `/data/docker`, runtime: `/var/lib/docker`, want: StatusPendingRestart},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := dataRootStatusItem(&DaemonConfig{DataRoot: tc.cfg}, &DaemonStatus{DataRoot: tc.runtime})
			if it.Status != tc.want {
				t.Fatalf("Status=%q，期望 %q（%+v）", it.Status, tc.want, it)
			}
		})
	}
}

// TestBuildDaemonStatusItemsNilConfig 配置读不到时全部 unknown，不臆断生效。
func TestBuildDaemonStatusItemsNilConfig(t *testing.T) {
	items := buildDaemonStatusItems(nil, &DaemonStatus{})
	if len(items) == 0 {
		t.Fatal("应返回占位状态项")
	}
	for _, it := range items {
		if it.Status != StatusUnknown {
			t.Fatalf("配置不可读时应为 unknown: %+v", it)
		}
	}
}

// TestBuildDaemonStatusItemsCoversKeys 汇总项应覆盖关键配置字段。
func TestBuildDaemonStatusItemsCoversKeys(t *testing.T) {
	items := buildDaemonStatusItems(&DaemonConfig{},
		&DaemonStatus{CgroupDriver: `systemd`, DataRoot: `/var/lib/docker`})
	keys := map[string]bool{}
	for _, it := range items {
		keys[it.Key] = true
	}
	for _, want := range []string{`live-restore`, `ipv6`, `experimental`, `cgroup-driver`, `data-root`} {
		if !keys[want] {
			t.Fatalf("缺少配置项 %q（实际 %v）", want, keys)
		}
	}
}
