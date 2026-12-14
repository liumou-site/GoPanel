// lxc_snapshots_test.go LXC 快照列表解析与路径收敛。
package container

import "testing"

func TestParseLXCSnapshotList(t *testing.T) {
	list := parseLXCSnapshotList("No snapshots\n")
	if len(list) != 0 {
		t.Fatalf("无快照时应返回空列表: %#v", list)
	}
	list = parseLXCSnapshotList("snap0 (/var/lib/lxc/demo/snaps) 2026:12:14 08:55:47\nsnap1 (/var/lib/lxc/demo/snaps) 2026:12:14 09:10:00\n")
	if len(list) != 2 || list[0].Name != `snap0` || list[1].Name != `snap1` {
		t.Fatalf("快照名称解析错误: %#v", list)
	}
	if list[0].CreatedAt != `2026:12:14 08:55:47` {
		t.Errorf("应去掉快照目录只保留创建时间: %#v", list[0])
	}
}

func TestNormalizeContainerPath(t *testing.T) {
	cases := map[string]string{
		``:            `/`,
		`/`:           `/`,
		`etc`:         `/etc`,
		`/etc/..`:     `/`,
		`/tmp/../etc`: `/etc`,
	}
	for input, want := range cases {
		got, err := normalizeContainerPath(input)
		if err != nil || got != want {
			t.Errorf("normalizeContainerPath(%q)=%q,%v want %q", input, got, err, want)
		}
	}
	if _, err := normalizeContainerPath("/tmp/\x00"); err == nil {
		t.Error("含 NUL 的路径应被拒绝")
	}
}
