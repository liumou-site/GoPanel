package systemcheck

import (
	"errors"
	"strings"
	"testing"
)

// fakeProbe 构造一个完全由测试数据驱动的 probe。
func fakeProbe(mounts []mountEntry) *probe {
	return &probe{
		ReadFile: func(string) (string, error) { return ``, errors.New(`not set`) },
		ReadDir:  func(string) ([]string, error) { return nil, errors.New(`not set`) },
		Statfs:   func(string) (*fsStat, error) { return nil, errors.New(`not set`) },
		Mounts:   func() []mountEntry { return mounts },
		Devices:  func() map[string]string { return map[string]string{} },
		LookPath: func(string) bool { return false },
		Run:      func(string, ...string) string { return `` },
		IsRoot:   func() bool { return true },
		IsLinux:  func() bool { return true },
	}
}

// withFstab 让 probe 返回指定 fstab 内容。
func withFstab(p *probe, text string) *probe {
	p.ReadFile = func(path string) (string, error) {
		if strings.Compare(path, `/etc/fstab`) == 0 {
			return text, nil
		}
		return ``, errors.New(`not found`)
	}
	return p
}

// withPVE 让 probe 返回 PVE 的 pmxcfs 特征文件（保留已有的 ReadFile 行为）。
func withPVE(p *probe) *probe {
	inner := p.ReadFile
	p.ReadFile = func(path string) (string, error) {
		if strings.Compare(path, `/etc/pve/.version`) == 0 {
			return `8.2.2`, nil
		}
		if inner != nil {
			return inner(path)
		}
		return ``, errors.New(`not found`)
	}
	return p
}

func TestParseFstabSkipsCommentsAndShortLines(t *testing.T) {
	text := `# /etc/fstab
UUID=abc-123 / ext4 defaults 0 1
/dev/vdb1	/data	xfs	defaults,noatime 0 2
broken line
`
	entries := parseFstab(text)
	if len(entries) != 2 {
		t.Fatalf(`期望解析出 2 条有效挂载项，实际 %d`, len(entries))
	}
	if strings.Compare(entries[0].Spec, `UUID=abc-123`) != 0 || strings.Compare(entries[0].Mount, `/`) != 0 || entries[0].Line != 2 {
		t.Fatalf(`第一条解析错误: %+v`, entries[0])
	}
	if strings.Compare(entries[1].Options, `defaults,noatime`) != 0 || entries[1].Line != 3 {
		t.Fatalf(`第二条解析错误: %+v`, entries[1])
	}
}

func TestNormalizeMount(t *testing.T) {
	cases := map[string]string{
		`/data/`:   `/data`,
		`/data`:    `/data`,
		`/`:        `/`,
		`//data//`: `/data`,
	}
	for in, want := range cases {
		if got := normalizeMount(in); strings.Compare(got, want) != 0 {
			t.Fatalf(`normalizeMount(%q) = %q，期望 %q`, in, got, want)
		}
	}
}

func TestCheckFstabReportsMissingEntry(t *testing.T) {
	p := withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `xfs`},
		{Device: `tmpfs`, Source: `tmpfs`, Path: `/run`, FSType: `tmpfs`},
	}), `UUID=root-uuid / ext4 defaults 0 1
`)
	items := checkFstab(p)
	var found bool
	for _, item := range items {
		if strings.Compare(item.Target, `/data`) == 0 && strings.Compare(item.Level, LevelWarning) == 0 {
			found = true
		}
		if strings.Compare(item.Target, `/run`) == 0 {
			t.Fatalf(`tmpfs 不应参与挂载持久化判定: %+v`, item)
		}
	}
	if !found {
		t.Fatalf(`期望报出 /data 未写入 fstab，实际: %+v`, items[0])
	}
}

func TestCheckFstabMatchesByDevice(t *testing.T) {
	// 挂载点写法不同（fstab 用 /data，实际挂在 /data/），但设备一致 → 不应报缺失
	p := withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data/`, FSType: `xfs`},
	}), `/dev/vdb1 /data xfs defaults 0 2
`)
	for _, item := range checkFstab(p) {
		if strings.Compare(item.Level, LevelOK) != 0 {
			t.Fatalf(`设备已声明却报问题: %+v`, item)
		}
	}
}

func TestCheckFstabReportsStaleEntry(t *testing.T) {
	p := withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
	}), `UUID=root / ext4 defaults 0 1
/dev/vdz9 /backup ext4 defaults 0 2
`)
	items := checkFstab(p)
	var stale bool
	for _, item := range items {
		if strings.Compare(item.Target, `/backup`) == 0 && strings.Compare(item.Level, LevelWarning) == 0 {
			stale = true
		}
	}
	if !stale {
		t.Fatalf(`期望报出 fstab 中失效的 /backup 条目`)
	}
}

func TestCheckFstabNoautoIgnored(t *testing.T) {
	p := withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
	}), `UUID=root / ext4 defaults 0 1
/dev/sdc1 /mnt/usb ext4 noauto 0 0
`)
	for _, item := range checkFstab(p) {
		if strings.Compare(item.Target, `/mnt/usb`) == 0 {
			t.Fatalf(`noauto 条目不应告警: %+v`, item)
		}
	}
}

func TestCheckFstabMissingFile(t *testing.T) {
	p := fakeProbe([]mountEntry{{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`}})
	p.ReadFile = func(string) (string, error) { return ``, errors.New(`no such file`) }
	items := checkFstab(p)
	if len(items) != 1 || strings.Compare(items[0].Level, LevelWarning) != 0 {
		t.Fatalf(`缺少 fstab 时应报 warning，实际 %+v`, items)
	}
}

func TestCheckFstabSkipsPVEClusterMounts(t *testing.T) {
	// PVE 上 /etc/pve（pmxcfs）与 /var/lib/lxcfs 由服务托管，不该要求写 fstab
	p := withPVE(withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/fuse`, Source: `/dev/fuse`, Path: `/etc/pve`, FSType: `fuse`},
		{Device: `lxcfs`, Source: `lxcfs`, Path: `/var/lib/lxcfs`, FSType: `fuse`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/var/lib/vz`, FSType: `ext4`},
	}), `UUID=root-uuid / ext4 defaults 0 1
`))
	items := checkFstab(p)
	for _, item := range items {
		if strings.Compare(item.Target, `/etc/pve`) == 0 || strings.Compare(item.Target, `/var/lib/lxcfs`) == 0 {
			t.Fatalf(`PVE 服务托管的挂载不应要求写 fstab: %+v`, item)
		}
	}
	var vzReported bool
	for _, item := range items {
		if strings.Compare(item.Target, `/var/lib/vz`) == 0 {
			vzReported = true
		}
	}
	if !vzReported {
		t.Fatalf(`/var/lib/vz 若是独立数据盘仍应提示补充 fstab`)
	}
}

func TestCheckFstabKeepsUserFuseMount(t *testing.T) {
	// 非 PVE 环境：rclone 这类用户自管的 fuse 挂载仍有持久化意义，不能跟着 PVE 一起排除
	p := withFstab(fakeProbe([]mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/fuse`, Source: `/dev/fuse`, Path: `/mnt/rclone`, FSType: `fuse`},
	}), `UUID=root-uuid / ext4 defaults 0 1
`)
	var found bool
	for _, item := range checkFstab(p) {
		if strings.Compare(item.Target, `/mnt/rclone`) == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf(`用户自管的 fuse 挂载仍应提示补充 fstab`)
	}
}
