// common.go 常见运维隐患体检的骨架与噪音控制。
//
// 七项（判定见 common_checks.go）都按「接手机器后半年内最可能出的事故」挑：
// swap 缺失导致 OOM 杀进程、时间漂移导致 TLS 校验与主从异常、core dump 落盘
// 吃满系统盘、/tmp 与根分区共享空间、resolv.conf 名解全断、软 RAID 静默降级、
// 曾发生 OOM kill。全部只读取证，不依赖发行版特性。
package systemcheck

import (
	"strings"
)

// swapWarnMemoryBytes 低于此内存且无 swap 时判 warning。
//
// 4 GiB：小内存机器没有 swap 时，一个构建任务或图片处理就能触发 OOM，
// 而 OOM killer 挑中的往往不是那个吃内存的进程（可能是 sshd 或数据库）；
// 内存更大的机器偶发峰值靠回收能撑住，提醒到 info 即可。
const swapWarnMemoryBytes = uint64(4) << 30

// commonOKMergedTitle 合并后的汇总 ok 项标题（去重与测试都依赖它）。
const commonOKMergedTitle = `常见隐患检查项均正常`

// checkCommon 系统常见隐患体检（swap / 时间同步 / core dump / 临时目录 / RAID / DNS / OOM）。
//
// 两条口径：
//   - **探不到就不出项**：容器 / 非 systemd 宿主上不少探针本就不可用，
//     为它们各报一条 info 等于给「确实没问题」的机器扣分（见 score.go）；
//     降级事实改由 Notes 说明（commonNotes），不隐瞒也不误伤。
//   - **ok 不逐条上报**：判 ok 的项统一合并成一条汇总（见 mergeCommonOK）。
func checkCommon(p *probe, mounts []mountEntry) []*Item {
	if p == nil {
		return nil
	}
	items := make([]*Item, 0, 8)
	items = append(items, checkSwap(p)...)
	items = append(items, checkTimeSync(p)...)
	items = append(items, checkCoreDump(p)...)
	items = append(items, checkTempDirs(p, mounts)...)
	items = append(items, checkResolv(p)...)
	items = append(items, checkRaid(p)...)
	items = append(items, checkOOMKill(p)...)
	return mergeCommonOK(items)
}

// commonNotes 采集受限说明（不扣分，但要让用户知道「这一项没查到」）。
//
// 与「出 info 项」的区别：info 项进 items 就要扣 1 分，而「探针不存在」
// 并不是机器的问题。分开记才不会把无故障机器判成亚健康。
func commonNotes(p *probe) []string {
	if p == nil {
		return nil
	}
	notes := make([]string, 0, 3)
	if strings.Compare(runCmd(p, `timedatectl`, `show`, `--property=NTPSynchronized`, `--value`), ``) == 0 {
		notes = append(notes, `timedatectl 不可用，跳过时间同步检查`)
	}
	if _, ok := readProcFile(p, `/proc/swaps`); !ok {
		notes = append(notes, `/proc/swaps 不可读，跳过 swap 检查`)
	}
	if _, ok := readProcFile(p, `/proc/mdstat`); !ok {
		notes = append(notes, `/proc/mdstat 不存在，未检查软 RAID 状态`)
	}
	return notes
}

// mergeCommonOK 把本类的 ok 项合并成一条汇总，保持「有问题的项」一条不少。
//
// 为什么无条件合并（而不是超过阈值才合并）：分值体系里 ok 扣 0 分，但每条 ok
// 仍独立计入维度；更关键的是「无问题应满分 100」这条老口径不能被新类别打破——
// 一台各项都正常的机器，七项系统检查产出的七条绿条不该把它从 100 拉到 99。
// 合并后无论多正常，本类只留一条汇总。
func mergeCommonOK(items []*Item) []*Item {
	oks, others := make([]*Item, 0, len(items)), make([]*Item, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if strings.Compare(item.Level, LevelOK) == 0 {
			oks = append(oks, item)
			continue
		}
		others = append(others, item)
	}
	if len(oks) == 0 {
		return items // 有问题项但没有 ok：保持原样，不凭空造一条「都正常」
	}
	titles := make([]string, 0, len(oks))
	for _, item := range oks {
		titles = append(titles, strings.TrimPrefix(item.Title, `正常：`))
	}
	return append(others, &Item{
		Category: CategorySystem,
		Level:    LevelOK,
		Title:    commonOKMergedTitle,
		Detail:   strings.Join(titles, `；`),
	})
}

// readProcFile 读 /proc 与 /etc 下的探测文件（测试里 ReadFile 可能为 nil）。
func readProcFile(p *probe, path string) (string, bool) {
	if p.ReadFile == nil {
		return ``, false
	}
	content, err := p.ReadFile(path)
	if err != nil {
		return ``, false
	}
	return content, true
}

// runCmd 执行只读命令（测试里 Run 可能为 nil；命令不可用统一按空串处理）。
func runCmd(p *probe, name string, args ...string) string {
	if p.Run == nil {
		return ``
	}
	return strings.TrimSpace(p.Run(name, args...))
}

// parseMemTotal 从 /proc/meminfo 里取 MemTotal（字节）。
func parseMemTotal(p *probe) (uint64, bool) {
	content, ok := readProcFile(p, `/proc/meminfo`)
	if !ok {
		return 0, false
	}
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.Compare(fields[0], `MemTotal:`) != 0 {
			continue
		}
		kb, ok := firstUint([]string{fields[1]})
		if !ok {
			return 0, false
		}
		// meminfo 以 kB 计（内核历史上按 1024 计，与 KiB 同义）
		return kb * 1024, true
	}
	return 0, false
}

// longestMount 按最长前缀找出 path 归属的挂载点（"是不是独立分区"的判据）。
//
// 例：mounts 里有 / 和 /var，/var/tmp 归属 /var；只有 / 时 /tmp 与 /var/tmp 都归属 /。
func longestMount(mounts []mountEntry, path string) (mountEntry, bool) {
	target := normalizeMount(path)
	best, found := mountEntry{}, false
	for _, m := range mounts {
		mount := normalizeMount(m.Path)
		if !mountContains(mount, target) {
			continue
		}
		if !found || len(mount) > len(normalizeMount(best.Path)) {
			best, found = m, true
		}
	}
	return best, found
}

// mountContains 判断 mount 是否为 target 本身或它的上级目录。
//
// 必须按路径分隔符比：/var 不能算 /varia 的上级，否则 /varia 会被误判成在独立分区上。
func mountContains(mount, target string) bool {
	if strings.Compare(mount, target) == 0 {
		return true
	}
	if strings.Compare(mount, `/`) == 0 {
		return true
	}
	return strings.HasPrefix(target, mount+`/`)
}

// isIndependentMount /tmp、/var/tmp 是否为独立挂载点（有则不与根分区共享空间）。
func isIndependentMount(mounts []mountEntry, path string) bool {
	m, ok := longestMount(mounts, path)
	return ok && strings.Compare(normalizeMount(m.Path), `/`) != 0
}
