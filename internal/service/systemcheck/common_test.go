package systemcheck

import (
	"strings"
	"testing"
)

func TestCheckSwap(t *testing.T) {
	meminfo := func(kb string) map[string]string {
		return map[string]string{`/proc/meminfo`: "MemTotal:       " + kb + " kB\nMemFree:  1000 kB\n"}
	}
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  `无 swap 且内存 2GiB → warning`,
			files: map[string]string{`/proc/swaps`: "Filename Type Size Used Priority\n", `/proc/meminfo`: meminfo(`2097152`)[`/proc/meminfo`]},
			want:  LevelWarning,
		},
		{
			name:  `无 swap 且内存 8GiB → info`,
			files: map[string]string{`/proc/swaps`: "Filename Type Size Used Priority\n", `/proc/meminfo`: meminfo(`8388608`)[`/proc/meminfo`]},
			want:  LevelInfo,
		},
		{
			name: `有 swap → ok`,
			files: map[string]string{`/proc/swaps`: "Filename\tType\tSize\tUsed\tPriority\n/swapfile file 2097148 0 -2\n",
				`/proc/meminfo`: meminfo(`2097152`)[`/proc/meminfo`]},
			want: LevelOK,
		},
	}
	for _, c := range cases {
		item := singleItem(t, checkSwap(filesProbe(c.files)))
		if strings.Compare(item.Level, c.want) != 0 || strings.Compare(item.Category, CategorySystem) != 0 {
			t.Fatalf(`%s：期望 %s/%s，实际 %s/%s`, c.name, c.want, CategorySystem, item.Level, item.Category)
		}
	}
}

func TestCheckSwapWithDetailTotal(t *testing.T) {
	// 2 GiB swap（单位 kB）：总量应出现在 Detail 里
	p := filesProbe(map[string]string{`/proc/swaps`: "Filename Type Size Used Priority\n/swapfile file 2097152 0 -2\n"})
	item := singleItem(t, checkSwap(p))
	if strings.Compare(item.Detail, ``) == 0 || !strings.Contains(item.Detail, `2.0 GB`) {
		t.Fatalf(`Detail 应报出 swap 总量，实际 %q`, item.Detail)
	}
}

func TestCheckTimeSync(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want string // 空表示「不产出任何项」
	}{
		{`未同步 → warning`, `no`, LevelWarning},
		{`已同步 → ok`, `yes`, LevelOK},
		// 探不到就不说话：容器 / 非 systemd 宿主上 timedatectl 本就不可用，
		// 报 info 等于给没问题的机器扣分（降级事实进 Report.Notes）。
		{`命令不可用 → 不出项`, ``, ``},
	}
	for _, c := range cases {
		outputs := map[string]string{}
		if strings.Compare(c.out, ``) != 0 {
			outputs[`timedatectl show`] = c.out
		}
		items := checkTimeSync(withRun(filesProbe(nil), outputs))
		if strings.Compare(c.want, ``) == 0 {
			if len(items) != 0 {
				t.Fatalf(`%s：不应产出体检项，实际 %+v`, c.name, items[0])
			}
			continue
		}
		item := singleItem(t, items)
		if strings.Compare(item.Level, c.want) != 0 {
			t.Fatalf(`%s：期望 %s，实际 %s`, c.name, c.want, item.Level)
		}
	}
}

func TestCheckCoreDump(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		want    string
	}{
		{`落地成本机文件 → warning`, `core`, LevelWarning},
		{`管道给 systemd-coredump → ok`, `|/lib/systemd/systemd-coredump %P %u`, LevelOK},
		{`指向 /dev/null → ok`, `/dev/null`, LevelOK},
	}
	for _, c := range cases {
		p := filesProbe(map[string]string{`/proc/sys/kernel/core_pattern`: c.pattern + "\n"})
		item := singleItem(t, checkCoreDump(p))
		if strings.Compare(item.Level, c.want) != 0 {
			t.Fatalf(`%s：期望 %s，实际 %s`, c.name, c.want, item.Level)
		}
	}
}

func TestCheckCoreDumpMissing(t *testing.T) {
	if items := checkCoreDump(filesProbe(nil)); len(items) != 0 {
		t.Fatalf(`读不到 core_pattern 时不应产出 item，实际 %d 条`, len(items))
	}
}

func TestCheckTempDirs(t *testing.T) {
	rootMounts := []mountEntry{{Device: `/dev/vda1`, Path: `/`, FSType: `ext4`}}
	fullRoot := smallStat(int64(100<<30), 85) // 根分区 85%
	cases := []struct {
		name   string
		mounts []mountEntry
		stat   *fsStat
		want   string
	}{
		{`都与根分区共享且根分区 ≥80% → warning`, rootMounts, fullRoot, LevelWarning},
		{`与根分区共享但根分区空闲 → ok`, rootMounts, smallStat(int64(100<<30), 20), LevelOK},
		{
			name: `独立挂载 → ok`,
			mounts: []mountEntry{
				{Device: `/dev/vda1`, Path: `/`},
				{Device: `tmpfs`, Path: `/tmp`},
				{Device: `/dev/vdb1`, Path: `/var`},
			},
			stat: fullRoot,
			want: LevelOK,
		},
	}
	for _, c := range cases {
		p := fixedStatfs(filesProbe(nil), c.stat)
		item := singleItem(t, checkTempDirs(p, c.mounts))
		if strings.Compare(item.Level, c.want) != 0 {
			t.Fatalf(`%s：期望 %s，实际 %s`, c.name, c.want, item.Level)
		}
	}
}

func TestLongestMount(t *testing.T) {
	mounts := []mountEntry{{Path: `/`}, {Path: `/var/`}, {Path: `/varia`}}
	if m, ok := longestMount(mounts, `/var/tmp`); !ok || strings.Compare(m.Path, `/var/`) != 0 {
		t.Fatalf(`/var/tmp 应归属 /var/，实际 %+v ok=%v`, m, ok)
	}
	if m, ok := longestMount(mounts, `/varia/tmp`); !ok || strings.Compare(m.Path, `/varia`) != 0 {
		t.Fatalf(`/varia/tmp 应归属 /varia，实际 %+v ok=%v`, m, ok)
	}
	if isIndependentMount(mounts, `/tmp`) {
		t.Fatalf(`只有 / 时 /tmp 不应被判为独立挂载`)
	}
}

func TestCheckResolv(t *testing.T) {
	cases := []struct {
		name    string
		content string
		active  string
		want    string
		wantN   int
	}{
		{`无 nameserver → warning`, "# empty\nsearch local\n", ``, LevelWarning, 1},
		{
			name:    `仅 127.0.0.53 且 resolved 未运行 → warning`,
			content: "nameserver 127.0.0.53\noptions edns0\n", active: `inactive`, want: LevelWarning, wantN: 1,
		},
		{
			name:    `仅 127.0.0.53 且 resolved 运行中 → ok`,
			content: "nameserver 127.0.0.53\n", active: `active`, want: LevelOK, wantN: 1,
		},
		{`正常上游 DNS → ok`, "nameserver 223.5.5.5\nnameserver 1.1.1.1\n", ``, LevelOK, 1},
	}
	for _, c := range cases {
		outputs := map[string]string{`systemctl is-active`: c.active}
		p := withRun(filesProbe(map[string]string{`/etc/resolv.conf`: c.content}), outputs)
		items := checkResolv(p)
		item := singleItem(t, items)
		if strings.Compare(item.Level, c.want) != 0 {
			t.Fatalf(`%s：期望 %s，实际 %s（%+v）`, c.name, c.want, item.Level, item)
		}
	}
}

func TestCheckRaid(t *testing.T) {
	degraded := "Personalities : [raid1]\nmd0 : active raid1 sda1[0] sdb1[2](F)\n      1046528 blocks super 1.2 [2/1] [U_]\n"
	healthy := "Personalities : [raid1]\nmd0 : active raid1 sda1[0] sdb1[1]\n      1046528 blocks super 1.2 [2/2] [UU]\n"
	cases := []struct {
		name  string
		files map[string]string
		want  string
		wantN int
	}{
		{`降级 → error`, map[string]string{`/proc/mdstat`: degraded}, LevelError, 1},
		{`健康 → ok`, map[string]string{`/proc/mdstat`: healthy}, LevelOK, 1},
		{`没有 mdstat → 不产出 item`, map[string]string{}, ``, 0},
	}
	for _, c := range cases {
		items := checkRaid(filesProbe(c.files))
		if len(items) != c.wantN {
			t.Fatalf(`%s：期望 %d 条，实际 %d 条`, c.name, c.wantN, len(items))
		}
		if c.wantN > 0 && strings.Compare(items[0].Level, c.want) != 0 {
			t.Fatalf(`%s：期望 %s，实际 %s`, c.name, c.want, items[0].Level)
		}
	}
}

func TestCheckOOMKill(t *testing.T) {
	outputs := map[string]string{`journalctl -k`: "kernel: Out of memory: Killed process 1234 (java)"}
	items := checkOOMKill(withRun(filesProbe(nil), outputs))
	if item := singleItem(t, items); strings.Compare(item.Level, LevelInfo) != 0 {
		t.Fatalf(`有 OOM 记录应为 info，实际 %s`, item.Level)
	}
	if items := checkOOMKill(withRun(filesProbe(nil), map[string]string{})); len(items) != 0 {
		t.Fatalf(`无输出时不应产出 item，实际 %d 条`, len(items))
	}
}

func TestCheckCommonMergeOK(t *testing.T) {
	// 一台「样样正常」的机器：6 项 ok 加 OOM 有记录，超过上限后合并成一条
	files := map[string]string{
		`/proc/swaps`:                   "Filename Type Size Used Priority\n/swapfile file 2097152 0 -2\n",
		`/proc/sys/kernel/core_pattern`: "|/lib/systemd/systemd-coredump\n",
		`/proc/mdstat`:                  "md0 : active raid1 sda1[0] sdb1[1]\n      1046528 blocks [2/2] [UU]\n",
		`/etc/resolv.conf`:              "nameserver 223.5.5.5\n",
	}
	p := fixedStatfs(filesProbe(files), smallStat(int64(100<<30), 20))
	p = withRun(p, map[string]string{
		`timedatectl show`: `yes`,
		`journalctl -k`:    `kernel: Out of memory: Killed process 1 (x)`,
	})
	items := checkCommon(p, []mountEntry{{Path: `/`}})
	okCount := 0
	for _, item := range items {
		if strings.Compare(item.Category, CategorySystem) != 0 {
			t.Fatalf(`全部体检项都应属 %s 类，实际 %+v`, CategorySystem, item)
		}
		if strings.Compare(item.Level, LevelOK) == 0 {
			okCount++
			// 无论七项里多少项正常，ok 都必须合成一条：
			// 逐条绿条会把「无问题应满分 100」的机器拉到 99。
			if strings.Compare(item.Title, commonOKMergedTitle) != 0 {
				t.Fatalf(`ok 项应合并为汇总项，实际 %q`, item.Title)
			}
		}
	}
	if okCount != 1 {
		t.Fatalf(`合并后应只剩 1 条 ok，实际 %d 条`, okCount)
	}
	var info int
	for _, item := range items {
		if strings.Compare(item.Level, LevelInfo) == 0 {
			info++
		}
	}
	if info != 1 {
		t.Fatalf(`OOM 记录应保留为 info，实际 info %d 条`, info)
	}
}

func TestCheckCommonNilProbe(t *testing.T) {
	if items := checkCommon(nil, nil); items != nil {
		t.Fatalf(`nil probe 应返回 nil，实际 %d 条`, len(items))
	}
}

func TestCommonNotesRecordsDegrade(t *testing.T) {
	// 探针不可用时不出体检项，但要在 Notes 留痕：
	// 「没查到」与「查了没问题」对用户是两回事，不能静默当满分。
	notes := commonNotes(filesProbe(nil))
	if len(notes) == 0 {
		t.Fatal(`探针全不可用时 Notes 应记录降级说明`)
	}
	full := filesProbe(map[string]string{
		`/proc/swaps`:  "Filename Type Size Used Priority\n/swapfile file 2097152 0 -2\n",
		`/proc/mdstat`: "md0 : active raid1 sda1[0] sdb1[1]\n",
	})
	if got := commonNotes(withRun(full, map[string]string{`timedatectl show`: `yes`})); len(got) != 0 {
		t.Fatalf(`探针齐全时不应有降级说明，实际 %v`, got)
	}
}
