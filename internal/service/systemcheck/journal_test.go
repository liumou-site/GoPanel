package systemcheck

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// journalFake 让 probe 按路径 / 命令返回预设值，模拟一台具体宿主机。
type journalFake struct {
	dirs  map[string]bool   // ReadDir 可读的目录
	conf  string            // journald.conf 内容（空 = 文件不存在）
	sizes map[string]uint64 // 目录 / 文件的体积
	noDu  bool              // du 命令不可用（返回空串）
	statf *fsStat           // /var/log 所在分区（nil = statfs 失败）
}

// probe 依据 journalFake 造一个 probe。
func (f journalFake) probe(t *testing.T) *probe {
	t.Helper()
	p := fakeProbe(nil)
	p.ReadDir = func(path string) ([]string, error) {
		if f.dirs[path] {
			return []string{`system.journal`}, nil
		}
		return nil, errors.New(`not found`)
	}
	p.ReadFile = func(path string) (string, error) {
		if strings.Compare(path, journaldConfPath) == 0 && strings.Compare(f.conf, ``) != 0 {
			return f.conf, nil
		}
		return ``, errors.New(`not found`)
	}
	p.Statfs = func(string) (*fsStat, error) {
		if f.statf == nil {
			return nil, errors.New(`statfs failed`)
		}
		return f.statf, nil
	}
	p.Run = func(name string, args ...string) string {
		if strings.Compare(name, `du`) == 0 && f.noDu {
			return ``
		}
		if len(args) == 0 {
			return ``
		}
		size, ok := f.sizes[args[len(args)-1]]
		if !ok {
			return ``
		}
		return strconv.FormatUint(size, 10) // du -sb / stat -c %s 的首列都是裸字节数
	}
	return p
}

// findItem 按标题关键字找第一条体检项。
func findItem(items []*Item, keyword string) *Item {
	for _, item := range items {
		if item != nil && strings.Contains(item.Title, keyword) {
			return item
		}
	}
	return nil
}

// mountStat 造一个「总量 50 GiB、已用 used%」的分区。
func mountStat(usedPercent uint64) *fsStat {
	const blocks = 13107200 // 50 GiB / 4 KiB
	return &fsStat{
		BlockSize: 4096, Blocks: blocks,
		BlocksFree: blocks * (100 - usedPercent) / 100, BlocksAvail: blocks * (100 - usedPercent) / 100,
	}
}

func TestJournaldSizeThresholds(t *testing.T) {
	cases := []struct {
		name  string
		size  uint64
		level string
	}{
		{name: `远低于提醒线`, size: 300 << 20, level: LevelOK},
		{name: `恰好等于提醒线不误报`, size: JournalWarnBytes, level: LevelOK},
		{name: `刚过提醒线`, size: JournalWarnBytes + 1, level: LevelWarning},
		{name: `恰好等于故障线`, size: JournalErrorBytes, level: LevelWarning},
		{name: `刚过故障线`, size: JournalErrorBytes + 1, level: LevelError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := journalFake{
				dirs:  map[string]bool{journalPersistDir: true, logrotateConfDir: true},
				sizes: map[string]uint64{journalPersistDir: c.size},
				conf:  "[Journal]\nSystemMaxUse=1G\n",
			}
			item := findItem(checkJournal(f.probe(t)), `journald 日志占用`)
			if item == nil {
				t.Fatalf(`未产出 journald 体积项`)
			}
			if strings.Compare(item.Level, c.level) != 0 || strings.Compare(item.Category, CategoryLog) != 0 || strings.Compare(item.Target, journalPersistDir) != 0 {
				t.Fatalf(`体积 %d 期望 %s，实际 %+v`, c.size, c.level, item)
			}
		})
	}
}

func TestJournalSizeUnmeasurableDegrades(t *testing.T) {
	f := journalFake{dirs: map[string]bool{journalPersistDir: true}, noDu: true, conf: "[Journal]\nSystemMaxUse=1G\n"}
	items := checkJournal(f.probe(t))
	for _, item := range items {
		if strings.Compare(item.Level, LevelInfo) != 0 {
			t.Fatalf(`du 不可用时不得给出确定性结论: %+v`, item)
		}
		if strings.Contains(item.Title, `0 B`) {
			t.Fatalf(`不得把测量失败说成 0 字节: %s`, item.Title)
		}
	}
	if findItem(items, `无法测量`) == nil {
		t.Fatalf(`期望 info「无法测量」，实际 %+v`, items)
	}
}

func TestJournalVolatileDirIsInfo(t *testing.T) {
	// 易失目录里堆到 6 GiB 也不占系统分区：只提示，不报 warning / error
	f := journalFake{dirs: map[string]bool{journalVolatileDir: true}, sizes: map[string]uint64{journalVolatileDir: 6 << 30}}
	items := checkJournal(f.probe(t))
	item := findItem(items, `易失目录`)
	if item == nil || strings.Compare(item.Level, LevelInfo) != 0 {
		t.Fatalf(`期望 info 易失目录提示，实际 %+v`, items)
	}
	if !strings.Contains(item.Advice, `Storage=persistent`) || !strings.Contains(item.Detail, `重启即丢`) {
		t.Fatalf(`易失目录文案需点明重启即丢并给出 Storage=persistent: %+v`, item)
	}
	if findItem(items, `SystemMaxUse`) != nil {
		t.Fatalf(`易失目录不应再核对配置上限`)
	}
}

func TestJournalNoJournald(t *testing.T) {
	// 有持久目录但没有 journald.conf：按「未检测到 systemd-journald」处理
	f := journalFake{dirs: map[string]bool{journalPersistDir: true}, sizes: map[string]uint64{journalPersistDir: 100 << 20}}
	item := findItem(checkJournal(f.probe(t)), `未检测到 systemd-journald`)
	if item == nil || strings.Compare(item.Level, LevelInfo) != 0 || strings.Compare(item.Target, journaldConfPath) != 0 {
		t.Fatalf(`期望 info「未检测到 systemd-journald」，实际 %+v`, item)
	}
}

func TestJournalNoJournalDirIsSilent(t *testing.T) {
	// 没有 systemd-journald 的机器不该被判成问题：一条都不产出（info 也会扣分）
	if items := checkJournal(journalFake{}.probe(t)); len(items) != 0 {
		t.Fatalf(`无 journal 目录时不应产出体检项，实际 %+v`, items)
	}
}

func TestJournalConfSystemMaxUse(t *testing.T) {
	cases := []struct {
		name    string
		conf    string
		wantVal string // 非空表示应判为已配置上限
	}{
		{name: `已配置上限`, conf: "[Journal]\nSystemMaxUse=512M\n", wantVal: `512M`},
		{name: `注释掉等同于未配`, conf: "[Journal]\n#SystemMaxUse=1G\n"},
		{name: `仅有分号注释`, conf: "[Journal]\n;SystemMaxUse=1G\n"},
		{name: `空值不算配置`, conf: "[Journal]\nSystemMaxUse=\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := journalFake{
				dirs:  map[string]bool{journalPersistDir: true},
				sizes: map[string]uint64{journalPersistDir: 3 << 30},
				conf:  c.conf,
			}
			items := checkJournal(f.probe(t))
			okItem := findItem(items, `已配置日志上限`)
			if strings.Compare(c.wantVal, ``) != 0 {
				if okItem == nil || strings.Compare(okItem.Level, LevelOK) != 0 || !strings.Contains(okItem.Detail, c.wantVal) {
					t.Fatalf(`期望 ok 项并在 Detail 报出 %s，实际 %+v`, c.wantVal, okItem)
				}
				return
			}
			if okItem != nil {
				t.Fatalf(`不应判定为已配置上限: %+v`, okItem)
			}
			item := findItem(items, `未配置 SystemMaxUse`)
			if item == nil || strings.Compare(item.Level, LevelWarning) != 0 || !strings.Contains(item.Advice, `SystemMaxUse=1G`) {
				t.Fatalf(`日志 3 GiB 未配上限应 warning 并给出可复制配置，实际 %+v`, item)
			}
		})
	}
}

func TestJournalConfMissingLimitBelowThreshold(t *testing.T) {
	// 未配上限但日志不大（800 MiB）：不提醒，避免每台新机都挂一条 warning
	f := journalFake{
		dirs:  map[string]bool{journalPersistDir: true},
		sizes: map[string]uint64{journalPersistDir: 800 << 20},
		conf:  "[Journal]\n#SystemMaxUse=4G\n",
	}
	if item := findItem(checkJournal(f.probe(t)), `未配置 SystemMaxUse`); item != nil {
		t.Fatalf(`日志未过 1 GiB 不应提醒上限: %+v`, item)
	}
}

func TestJournalMountUsageCorrelation(t *testing.T) {
	cases := []struct {
		name string
		size uint64
		warn bool
	}{
		{name: `分区吃紧且日志够大`, size: 1 << 30, warn: true},
		{name: `日志太小不足以背锅`, size: 100 << 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := journalFake{
				dirs:  map[string]bool{journalPersistDir: true},
				sizes: map[string]uint64{journalPersistDir: c.size},
				conf:  "[Journal]\nSystemMaxUse=1G\n",
				statf: mountStat(90),
			}
			item := findItem(checkJournal(f.probe(t)), `使用率 90.0%`)
			if c.warn != (item != nil && strings.Compare(item.Level, LevelWarning) == 0) {
				t.Fatalf(`期望 warn=%v，实际 %+v`, c.warn, item)
			}
		})
	}
}

func TestLogFileSizeThresholds(t *testing.T) {
	cases := []struct {
		size uint64
		warn bool
	}{
		{size: LogFileWarnBytes},
		{size: LogFileWarnBytes + 1, warn: true},
		{size: 10 << 20},
	}
	for _, c := range cases {
		f := journalFake{dirs: map[string]bool{logrotateConfDir: true}, sizes: map[string]uint64{`/var/log/syslog`: c.size}}
		item := findItem(checkJournal(f.probe(t)), `syslog 已达`)
		switch {
		case !c.warn && item != nil:
			t.Fatalf(`体积 %d 不应提醒，实际 %+v`, c.size, item)
		case c.warn && (item == nil || strings.Compare(item.Level, LevelWarning) != 0 || strings.Compare(item.Target, `/var/log/syslog`) != 0):
			t.Fatalf(`体积 %d 应提醒并指向该文件，实际 %+v`, c.size, item)
		}
	}
}

func TestLogFileMissingFilesAreSilent(t *testing.T) {
	// 所有日志路径都读不到：不应为每个文件各产出一条 ok 项
	f := journalFake{dirs: map[string]bool{logrotateConfDir: true}}
	for _, item := range checkJournal(f.probe(t)) {
		t.Fatalf(`不存在的日志文件不应产出条目: %+v`, item)
	}
}

func TestLogrotateMissing(t *testing.T) {
	// /etc/logrotate.d 不可读：只有存在超过 1 GiB 的日志才提醒
	f := journalFake{sizes: map[string]uint64{`/var/log/syslog`: LogFileWarnBytes + 1}}
	item := findItem(checkJournal(f.probe(t)), `未配置日志轮转`)
	if item == nil || strings.Compare(item.Level, LevelWarning) != 0 || strings.Compare(item.Target, logrotateConfDir) != 0 {
		t.Fatalf(`期望 warning「未配置日志轮转」: %+v`, item)
	}
	small := journalFake{sizes: map[string]uint64{`/var/log/syslog`: LogrotateMissingMinBytes - 1}}
	if item := findItem(checkJournal(small.probe(t)), `未配置日志轮转`); item != nil {
		t.Fatalf(`日志不超过 1 GiB 不必提醒轮转: %+v`, item)
	}
}
