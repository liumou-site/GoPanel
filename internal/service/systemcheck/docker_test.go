package systemcheck

import (
	"errors"
	"strings"
	"testing"
)

// dockerFake 组装一个「装了 Docker」的假宿主机。
//
// gotDirs 决定 /var/lib/docker 是否存在，文件与 du 结果按 map 返回。
func dockerFake(dirExists, hasBin bool, files, du map[string]string) *probe {
	p := fakeProbe([]mountEntry{{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`}})
	p.ReadFile = func(path string) (string, error) {
		if text, ok := files[path]; ok {
			return text, nil
		}
		return ``, errors.New(`no such file`)
	}
	// 数据目录可能被 daemon.json 的 data-root 改走（/data/docker 之类），
	// 所以「目录存在」按「是否在 du 表里被测过」判，而不是钉死 /var/lib/docker。
	p.ReadDir = func(path string) ([]string, error) {
		if !dirExists {
			return nil, errors.New(`no such dir`)
		}
		if strings.Compare(path, dockerDefaultRoot) == 0 {
			return []string{`containers`}, nil
		}
		if _, ok := du[path]; ok {
			return []string{`image`}, nil
		}
		return nil, errors.New(`no such dir`)
	}
	p.LookPath = func(name string) bool { return hasBin && strings.Compare(name, `docker`) == 0 }
	p.Run = func(name string, args ...string) string {
		if strings.Compare(name, `du`) != 0 || len(args) < 2 {
			return ``
		}
		if size, ok := du[args[len(args)-1]]; ok {
			// du -sb 的真实输出是「字节数<TAB>路径」。这里必须用 "\t"：
			// 写成 raw string `\t` 得到的是字面量反斜杠加 t，parseDuBytes 解析失败，
			// 用量项会一律降级成「体积无法测量」。
			return size + "\t" + args[len(args)-1]
		}
		return ``
	}
	return p
}

// rootAndData 多分区环境：根分区 + 一块独立数据盘。
func rootAndData() []mountEntry {
	return []mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `xfs`},
	}
}

func TestCheckDockerNotInstalled(t *testing.T) {
	// 目录不存在、无 docker 命令、docker info 无输出 → 一条都不产出
	p := dockerFake(false, false, nil, nil)
	if items := checkDocker(p, rootAndData()); len(items) != 0 {
		t.Fatalf(`未装 Docker 时不应产出任何体检项，实际 %d 条：%+v`, len(items), items[0])
	}
}

func TestCheckDockerInstalledByCommandOnly(t *testing.T) {
	// 只有命令行（没跑过容器，目录还没生成）也算装了
	items := checkDocker(dockerFake(false, true, nil, nil), rootAndData())
	if len(items) == 0 {
		t.Fatalf(`docker 命令存在却没有任何体检项`)
	}
	for _, item := range items {
		if strings.Compare(item.Category, CategoryDocker) != 0 {
			t.Fatalf(`类别必须是 docker: %+v`, item)
		}
	}
}

func TestCheckDockerRootLocation(t *testing.T) {
	cases := []struct {
		name    string
		mounts  []mountEntry
		files   map[string]string
		wantLvl string
		wantKey string
	}{
		{
			name:    `单分区：跳过判定，给 info`,
			mounts:  []mountEntry{{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`}},
			wantLvl: LevelInfo,
			wantKey: `单分区环境`,
		},
		{
			name: `只有 / 与 /boot 不算多分区`,
			mounts: []mountEntry{
				{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
				{Device: `/dev/vda2`, Source: `/dev/vda2`, Path: `/boot`, FSType: `ext4`},
			},
			wantLvl: LevelInfo,
			wantKey: `单分区环境`,
		},
		{
			name:    `多分区 + 默认目录落根分区：warning`,
			mounts:  rootAndData(),
			wantLvl: LevelWarning,
			wantKey: `落在系统盘`,
		},
		{
			name:    `多分区 + data-root 指向数据盘：ok`,
			mounts:  rootAndData(),
			files:   map[string]string{dockerDaemonFile: `{"data-root":"/data/docker"}`},
			wantLvl: LevelOK,
			wantKey: `独立分区 /data`,
		},
		{
			name: `路径尚未创建时沿父目录判归属（嵌套挂载取最长前缀）`,
			mounts: []mountEntry{
				{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
				{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `xfs`},
				{Device: `/dev/vdc1`, Source: `/dev/vdc1`, Path: `/data/docker`, FSType: `xfs`},
			},
			files:   map[string]string{dockerDaemonFile: `{"data-root":"/data/docker/lib"}`},
			wantLvl: LevelOK,
			wantKey: `独立分区 /data/docker`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := dockerFake(true, true, c.files, nil)
			p.Mounts = func() []mountEntry { return c.mounts }
			items := checkDocker(p, c.mounts)
			item := findItem(items, c.wantKey)
			if item == nil {
				t.Fatalf(`期望出现「%s」，实际: %+v`, c.wantKey, items)
			}
			if strings.Compare(item.Level, c.wantLvl) != 0 {
				t.Fatalf(`%s 级别应为 %s，实际 %s`, c.wantKey, c.wantLvl, item.Level)
			}
		})
	}
}

func TestCheckDockerRootDirPrefersLiveInfo(t *testing.T) {
	// 配置改了没重载：docker info 报的才是实际生效目录，按根分区告警
	p := dockerFake(false, true, nil, nil)
	p.Run = func(name string, args ...string) string {
		if strings.Compare(name, `docker`) == 0 {
			return `/var/lib/docker`
		}
		return ``
	}
	if got := dockerRootDir(p, daemonConfig{DataRoot: `/data/docker`}); strings.Compare(got, `/var/lib/docker`) != 0 {
		t.Fatalf(`应采信运行中 daemon 报告的目录，实际 %s`, got)
	}
	if item := findItem(checkDocker(p, rootAndData()), `落在系统盘`); item == nil {
		t.Fatalf(`info 报的目录在根分区，应告警`)
	}
	// info 拿不到时回落配置值
	p.Run = func(string, ...string) string { return `` }
	if got := dockerRootDir(p, daemonConfig{DataRoot: `/data/docker`}); strings.Compare(got, `/data/docker`) != 0 {
		t.Fatalf(`info 不可用时应回落 data-root，实际 %s`, got)
	}
}

func TestCheckDockerDaemonJSONInvalid(t *testing.T) {
	items := checkDocker(dockerFake(true, true, map[string]string{
		dockerDaemonFile: `{"data-root": "/data/docker",}`,
	}, nil), rootAndData())
	item := findItem(items, `daemon.json 无法解析`)
	if item == nil || strings.Compare(item.Level, LevelWarning) != 0 || strings.Compare(item.Target, dockerDaemonFile) != 0 {
		t.Fatalf(`daemon.json 语法错误应报 warning: %+v`, item)
	}
	// 解析失败时不该再判字段：不知道实际生效的是哪份配置
	if extra := findItem(items, `日志未限制大小`); extra != nil {
		t.Fatalf(`解析失败时不应再判 log-opts: %+v`, extra)
	}
}

func TestCheckDockerLogOptsMissing(t *testing.T) {
	cases := []struct {
		name string
		file string
		want bool
	}{
		{name: `无 daemon.json`, file: ``, want: true},
		{name: `有配置但缺 log-opts`, file: `{"data-root":"/data/docker"}`, want: true},
		{name: `配了 max-size`, file: `{"log-opts":{"max-size":"100m","max-file":"3"}}`, want: false},
		{name: `日志驱动自带轮转（journald）`, file: `{"log-driver":"journald"}`, want: false},
		{name: `日志驱动 json-file 仍要提示`, file: `{"log-driver":"json-file"}`, want: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{}
			if strings.Compare(c.file, ``) != 0 {
				files[dockerDaemonFile] = c.file
			}
			item := findItem(checkDocker(dockerFake(true, true, files, nil), rootAndData()), `日志未限制大小`)
			if (item != nil) != c.want {
				t.Fatalf(`期望出现=%v，实际 %+v`, c.want, item)
			}
			if item != nil && strings.Compare(item.Level, LevelInfo) != 0 {
				t.Fatalf(`日志上限缺失应为 info，实际 %s`, item.Level)
			}
		})
	}
}

func TestCheckDockerUsageAndLogSize(t *testing.T) {
	cases := []struct {
		name    string
		du      map[string]string
		wantLvl string // 空表示不期待用量项
		wantLog bool
	}{
		{name: `体积正常`, du: map[string]string{dockerDefaultRoot: `1073741824`}, wantLvl: LevelOK},
		{name: `超过 50 GiB → warning`, du: map[string]string{dockerDefaultRoot: `64424509440`}, wantLvl: LevelWarning},
		{name: `du 无输出 → 降级 info，不误报`, du: map[string]string{}, wantLvl: LevelInfo},
		{
			name:    `容器日志目录超过 1 GiB → warning`,
			du:      map[string]string{dockerDefaultRoot: `1073741824`, `/var/lib/docker/containers`: `2147483648`},
			wantLvl: LevelOK,
			wantLog: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			items := checkDocker(dockerFake(true, true, nil, c.du), rootAndData())
			// 测得到体积时标题是「…数据目录占用 …」，du 无输出时降级成
			// 「…数据目录体积无法测量」——两种都是同一个用量项。
			// 不能只按「数据目录」找：位置项「数据目录 … 落在系统盘」也含它。
			usage := findUsageItem(items)
			if usage == nil {
				t.Fatalf(`缺少用量项，实际: %+v`, items)
			}
			if strings.Compare(usage.Level, c.wantLvl) != 0 {
				t.Fatalf(`用量项应为 %s，实际 %s（%s）`, c.wantLvl, usage.Level, usage.Detail)
			}
			logItem := findItem(items, `容器日志占用`)
			if (logItem != nil) != c.wantLog {
				t.Fatalf(`容器日志告警期望=%v，实际 %+v`, c.wantLog, logItem)
			}
			if logItem != nil && strings.Compare(logItem.Level, LevelWarning) != 0 {
				t.Fatalf(`容器日志超 1 GiB 应为 warning，实际 %s`, logItem.Level)
			}
		})
	}
}

func TestCheckDockerUsagePartitionPressure(t *testing.T) {
	// 数据目录不大，但所在分区已用 85% → 仍要提醒（与 disk 类同口径）
	p := dockerFake(true, true, nil, map[string]string{dockerDefaultRoot: `1073741824`})
	p.Statfs = func(string) (*fsStat, error) {
		return &fsStat{BlockSize: 4096, Blocks: 1000, BlocksFree: 150, BlocksAvail: 150}, nil
	}
	item := findItem(checkDocker(p, rootAndData()), `数据目录占用`)
	if item == nil || strings.Compare(item.Level, LevelWarning) != 0 {
		t.Fatalf(`分区使用率偏高应报 warning: %+v`, item)
	}
	if !strings.Contains(item.Detail, `85.0%`) {
		t.Fatalf(`Detail 应带上分区使用率: %s`, item.Detail)
	}
}

func TestMountOfPath(t *testing.T) {
	mounts := []mountEntry{
		{Device: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/vdb1`, Path: `/data/`, FSType: `xfs`},
		{Device: `/dev/vdc1`, Path: `/data/docker`, FSType: `xfs`},
	}
	cases := []struct{ path, want string }{
		{`/var/lib/docker`, `/`},
		{`/data`, `/data`},
		{`/datastore/x`, `/`}, // 前缀相同但不是子路径
		{`/data/docker`, `/data/docker`},
		{`/data/docker/overlay2/deep`, `/data/docker`},
		{`/data/other`, `/data`},
	}
	for _, c := range cases {
		got, ok := mountOfPath(c.path, mounts)
		if !ok || strings.Compare(normalizeMount(got.Path), c.want) != 0 {
			t.Fatalf(`mountOfPath(%q) = %q/%v，期望 %q`, c.path, got.Path, ok, c.want)
		}
	}
	// 没有任何挂载点能匹配，也没有根分区 → 判不出来，交给调用方降级
	if _, ok := mountOfPath(`/var/lib/docker`, []mountEntry{{Path: `/data`, FSType: `xfs`}}); ok {
		t.Fatalf(`无根分区时应返回 false`)
	}
}

func TestCountDataPartitions(t *testing.T) {
	mounts := []mountEntry{
		{Device: `/dev/vda1`, Source: `/dev/vda1`, Path: `/`, FSType: `ext4`},
		{Device: `/dev/vda2`, Source: `/dev/vda2`, Path: `/boot`, FSType: `ext4`},
		{Device: `/dev/vda3`, Source: `/dev/vda3`, Path: `/boot/efi`, FSType: `vfat`},
		{Device: `proc`, Source: `proc`, Path: `/proc`, FSType: `proc`},
		{Device: `tmpfs`, Source: `tmpfs`, Path: `/run`, FSType: `tmpfs`},
	}
	if got := countDataPartitions(mounts); got != 1 {
		t.Fatalf(`只有根分区应为 1，实际 %d`, got)
	}
	more := append(mounts, mountEntry{Device: `/dev/vdb1`, Source: `/dev/vdb1`, Path: `/data`, FSType: `xfs`})
	if got := countDataPartitions(more); got != 2 {
		t.Fatalf(`加一块数据盘应为 2，实际 %d`, got)
	}
}

// findUsageItem 找出 Docker 数据目录体积项（正常态与降级态两种标题）。
func findUsageItem(items []*Item) *Item {
	for _, item := range items {
		if item == nil || strings.Compare(item.Category, CategoryDocker) != 0 {
			continue
		}
		if strings.Contains(item.Title, `数据目录占用`) ||
			strings.Contains(item.Title, `数据目录体积无法测量`) {
			return item
		}
	}
	return nil
}
