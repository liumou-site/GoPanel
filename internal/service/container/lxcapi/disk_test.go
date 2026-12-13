package lxcapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
)

func TestRootfsSpec(t *testing.T) {
	cases := []struct {
		raw  string
		kind string
		path string
	}{
		{`dir:/var/lib/lxc/demo/rootfs`, `dir`, `/var/lib/lxc/demo/rootfs`},
		{`loop:/vdb/lxc/demo/rootdev`, `loop`, `/vdb/lxc/demo/rootdev`},
		{`block:/dev/vg/demo`, `block`, `/dev/vg/demo`},
		{`"/var/lib/lxc/demo/rootfs"`, `dir`, `/var/lib/lxc/demo/rootfs`},
		{``, ``, ``},
	}
	for _, c := range cases {
		kind, path := rootfsSpec(containerConfig{values: map[string]string{`lxc.rootfs.path`: c.raw}})
		if kind != c.kind || path != c.path {
			t.Fatalf(`rootfsSpec(%q)=(%q,%q), want (%q,%q)`, c.raw, kind, path, c.kind, c.path)
		}
	}
}

func TestFormatDiskBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, `0 B`},
		{1024, `1 KiB`},
		{50 << 30, `50 GiB`},
		{1536 << 20, `1.5 GiB`},
	}
	for _, c := range cases {
		if got := formatDiskBytes(c.in); got != c.want {
			t.Fatalf(`formatDiskBytes(%d)=%q, want %q`, c.in, got, c.want)
		}
	}
}

func TestParseContainerConfigNetworkAndMounts(t *testing.T) {
	cfg := parseContainerConfig([]byte(`# comment
lxc.rootfs.path = dir:/var/lib/lxc/demo/rootfs
lxc.uts.name = demo
lxc.net.0.type = veth
lxc.net.0.link = lxcbr0
lxc.environment = FOO=bar
lxc.mount.entry = /tmp /tmp none bind 0 0
`))
	if got := cfg.values[`lxc.uts.name`]; got != `demo` {
		t.Fatalf(`uts.name=%q`, got)
	}
	if len(cfg.nets) != 1 || cfg.nets[0][`link`] != `lxcbr0` {
		t.Fatalf(`nets=%#v`, cfg.nets)
	}
	if len(cfg.env) != 1 || cfg.env[0] != `FOO=bar` {
		t.Fatalf(`env=%#v`, cfg.env)
	}
	if len(cfg.mounts) != 1 {
		t.Fatalf(`mounts=%#v`, cfg.mounts)
	}
}

func TestValidateDiskTarget(t *testing.T) {
	dirInfo := DiskInfo{RootfsType: `dir`, UsedBytes: 600 << 20}
	if err := validateDiskTarget(dirInfo, 50<<30); err != nil {
		t.Fatalf(`50 GiB 目录型扩容应通过: %v`, err)
	}
	if err := validateDiskTarget(dirInfo, 600<<20); err == nil {
		t.Fatal(`小于已用空间 + 余量应被拒绝`)
	}
	loopInfo := DiskInfo{RootfsType: `loop`, CapacityBytes: 10 << 30}
	if err := validateDiskTarget(loopInfo, 10<<30); err == nil {
		t.Fatal(`不大于当前容量的 loop 扩容应被拒绝`)
	}
	if err := validateDiskTarget(loopInfo, 50<<30); err != nil {
		t.Fatalf(`loop 扩容应通过: %v`, err)
	}
	if err := validateDiskTarget(loopInfo, diskMaxBytes+1); err == nil {
		t.Fatal(`超过上限应被拒绝`)
	}
}

func TestRewriteRootfsConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), `config`)
	content := "# keep\nlxc.rootfs.path = dir:/old/rootfs\nlxc.uts.name = old\nlxc.start.auto = 1\n"
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := rewriteRootfsConfig(path, `loop:/new/rootdev`, `demo`); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{`# keep`, `lxc.rootfs.path = loop:/new/rootdev`, `lxc.uts.name = demo`, `lxc.start.auto = 1`} {
		if !strings.Contains(text, want) {
			t.Fatalf(`配置缺少 %q:\n%s`, want, text)
		}
	}
	if strings.Contains(text, `dir:/old/rootfs`) {
		t.Fatalf(`旧 rootfs 未替换:\n%s`, text)
	}
}

func TestLXCDataDiskPaths(t *testing.T) {
	t.Setenv(`GOPANEL_LXC_DISK_DIR`, `/tmp/gopanel-disks`)
	if got := containerRootfsPath(101); got != `/tmp/gopanel-disks/101/rootfs` {
		t.Fatalf(`rootfs path=%q`, got)
	}
	if got := containerDataDiskPath(101, `data`); got != `/tmp/gopanel-disks/101/data` {
		t.Fatalf(`disk path=%q`, got)
	}
}

func TestDiskNameAndTargetValidation(t *testing.T) {
	for _, name := range []string{`data`, `disk-0`, `backup_1`} {
		if !validDiskName(name) {
			t.Fatalf(`磁盘名 %q 应合法`, name)
		}
	}
	for _, name := range []string{``, `rootfs`, `../etc`, `.hidden`, `bad name`} {
		if validDiskName(name) {
			t.Fatalf(`磁盘名 %q 应非法`, name)
		}
	}
	for _, target := range []string{`/mnt/data`, `/srv/app`} {
		if _, err := normalizeDiskTarget(target); err != nil {
			t.Fatalf(`目标 %q 应合法: %v`, target, err)
		}
	}
	for _, target := range []string{``, `mnt/data`, `/`, `/proc/x`, `/etc`, `/mnt/../etc`} {
		if _, err := normalizeDiskTarget(target); err == nil {
			t.Fatalf(`目标 %q 应非法`, target)
		}
	}
}

func TestDiskMountEntryRoundTrip(t *testing.T) {
	entry := diskMountEntry(`/opt/gopanel/data/lxc/disk/101/data`, `/mnt/data`)
	if !strings.Contains(entry, `bind,create=dir`) {
		t.Fatalf(`挂载项格式错误: %s`, entry)
	}
	cfg := parseContainerConfig([]byte(`lxc.mount.entry = ` + entry + "\n"))
	target, attached := diskMountTargetInConfig(cfg, `/opt/gopanel/data/lxc/disk/101/data`)
	if !attached || strings.Compare(target, `/mnt/data`) != 0 {
		t.Fatalf(`解析挂载项失败: %q %v`, target, attached)
	}
	if !targetInUse(cfg, `/opt/gopanel/data/lxc/disk/101/other`, `/mnt`) {
		t.Fatal(`父路径应判定为占用`)
	}
	if !targetInUse(cfg, `/opt/gopanel/data/lxc/disk/101/other`, `/mnt/data`) {
		t.Fatal(`相同目标应判定为占用`)
	}
}

func TestCreateDiskMountLines(t *testing.T) {
	lines := createDiskMountLines(101, []containermodel.CreateDiskOptions{
		{Name: `data`, Target: `/mnt/data`, Attach: true},
		{Name: `cold`, Target: `/mnt/cold`},
	})
	if len(lines) != 1 || !strings.Contains(lines[0], `/opt/gopanel/data/lxc/disk/101/data`) {
		t.Fatalf(`创建挂载行错误: %#v`, lines)
	}
}
