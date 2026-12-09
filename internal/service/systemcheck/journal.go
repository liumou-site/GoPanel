// journal.go 日志体积体检：journald 持久化日志 + 传统 syslog 大日志。
//
// 为什么单列一类：清理日志是「磁盘满」最廉价的止损手段，而日志恰恰最容易
// 无上限增长——journald 默认最多占所在分区的 10%，一条打满根分区的 journal
// 能让数据库直接写不进文件。这里只回答两个问题：journald 占了多少、有没有
// 配上限；传统日志文件有没有失控（logrotate 是否还在干活）。
//
// 判定口径：测不到就不说话。du / stat 拿不到输出时给 info，绝不当成 0 字节
// 报 ok——把「无法测量」说成「没问题」比漏报更误导。
package systemcheck

import (
	"fmt"
	"strconv"
	"strings"
)

// journald 日志体积阈值：2 GiB 提醒、4 GiB 告警。
//
// 2 GiB 基本等于「没配 SystemMaxUse」的信号（默认上限是分区 10%，分区越大放手越多）；
// 4 GiB 已接近多数发行版根分区（20~50 GiB）的 1/5，再涨一轮就写满，属必须止损。
const (
	JournalWarnBytes  = 2 << 30 // 2 GiB
	JournalErrorBytes = 4 << 30 // 4 GiB
)

// 日志与分区交叉判定的阈值。
//
// 只看绝对体积会漏掉小分区：16 GiB 机器上 1 GiB 日志不算离谱，但若分区使用率
// 同时过 80%，日志通常是长出来的那块肉。512 MiB 是「值得看一眼」的下限。
const (
	JournalMountWarnPercent  = 80.0      // 所在分区使用率提醒线（与 DiskWarnPercent 同口径）
	JournalMountMinBytes     = 512 << 20 // 低于此体积不参与「日志推高分区使用率」的推断
	JournalSysMaxAdviceBytes = 1 << 30   // 未配 SystemMaxUse 且日志超过此值才提醒
	LogFileWarnBytes         = 1 << 30   // 单文件 1 GiB：多半是 logrotate 失效
	LogrotateMissingMinBytes = 100 << 20 // 无 logrotate 配置时，日志超过此值才提醒
)

// 日志路径常量（集群里几乎只有这几个会长到 GB 级）。
const (
	journalPersistDir  = `/var/log/journal` // 持久目录：重启后保留
	journalVolatileDir = `/run/log/journal` // 易失目录：tmpfs，重启即丢
	journaldConfPath   = `/etc/systemd/journald.conf`
	journalMountPath   = `/var/log` // 持久日志所在分区（statfs 探测点）
	logrotateConfDir   = `/etc/logrotate.d`
)

// journalState 一次 journald 探测的原始结果。
type journalState struct {
	Size     uint64 // 日志目录字节数（仅在 Known 为真时有效）
	Dir      string // 实际命中的目录（持久 / 易失），空表示都没找到
	Volatile bool   // 命中的是 /run/log/journal（易失）
	Known    bool   // 体积是否真的测到了
}

// checkJournal 日志占用体检（journald 持久化大小 + 关键日志文件体积）。
func checkJournal(p *probe) []*Item {
	items := make([]*Item, 0, 6)
	items = append(items, journaldItems(p, probeJournal(p))...)
	return append(items, logFileItems(p)...)
}

// probeJournal 测量 journald 日志目录体积。
//
// 先持久后易失：两者可能同时存在（/var/log/journal 不可写时 systemd 才退到
// /run），只要持久目录在就按持久口径判定，避免同一批日志被算两遍。
func probeJournal(p *probe) journalState {
	for _, dir := range []string{journalPersistDir, journalVolatileDir} {
		if _, err := p.ReadDir(dir); err != nil {
			continue
		}
		size, ok := measureBytes(p, dir)
		return journalState{Size: size, Dir: dir, Volatile: strings.Compare(dir, journalVolatileDir) == 0, Known: ok}
	}
	return journalState{}
}

// measureBytes 用 du -sb 取目录字节数；命令不可用或输出异常时返回 false。
func measureBytes(p *probe, dir string) (uint64, bool) {
	return firstUint(strings.Fields(p.Run(`du`, `-sb`, dir)))
}

// fileSize 用 stat -c %s 取单文件字节数；文件不存在或无权限时返回 false。
func fileSize(p *probe, path string) (uint64, bool) {
	return firstUint(strings.Fields(p.Run(`stat`, `-c`, `%s`, path)))
}

// firstUint 取命令输出首列数字（du / stat 第一列都是裸字节数）。
func firstUint(fields []string) (uint64, bool) {
	if len(fields) == 0 {
		return 0, false
	}
	size, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return 0, false
	}
	return size, true
}

// journaldItems journald 相关的全部体检项（体积 + 配置上限）。
func journaldItems(p *probe, st journalState) []*Item {
	switch {
	case strings.Compare(st.Dir, ``) == 0:
		// 两个目录都没有：不是 systemd-journald 宿主（容器 / Devuan / Alpine）。
		// 刻意不出项：这类机器日志本就不落分区，而一条 info 也会扣分（见 score.go），
		// 会把「确实没问题」的机器从满分拉下来；真正该管的文件日志交给 logFileItems。
		return nil
	case !st.Known:
		return []*Item{{
			Category: CategoryLog,
			Level:    LevelInfo,
			Title:    `无法测量 journald 日志体积`,
			Detail:   fmt.Sprintf(`du -sb %s 未返回可用结果（命令不可用或权限不足），当前无法判断日志占用`, st.Dir),
			Target:   st.Dir,
			Advice:   `手工核对：journalctl --disk-usage；清理：journalctl --vacuum-size=1G`,
		}}
	}
	return append([]*Item{journalSizeItem(p, st)}, journalConfItems(p, st)...)
}

// journalSizeItem journald 日志体积判定（含易失目录提示与分区使用率交叉判断）。
func journalSizeItem(p *probe, st journalState) *Item {
	if item := journalLevelItem(st); strings.Compare(item.Level, LevelOK) != 0 {
		return item
	} else if crowded := journalMountItem(p, st); crowded != nil {
		return crowded
	}
	return journalLevelItem(st)
}

// journalLevelItem 按绝对体积给出级别与文案。
func journalLevelItem(st journalState) *Item {
	if st.Volatile {
		// /run 是 tmpfs：写得再多也不占系统分区，但机器一重启历史全丢
		return logItem(logItemParams{
			Level: LevelInfo,
			Title: `journald 日志占用 ` + humanBytes(st.Size) + `（易失目录）`,
			Detail: fmt.Sprintf(`%s 位于 /run（tmpfs，内存盘）：日志重启即丢，也不占用系统分区；当前 %s`,
				journalVolatileDir, humanBytes(st.Size)),
			Target: st.Dir,
			Advice: `如需保留历史日志：mkdir -p /var/log/journal，在 /etc/systemd/journald.conf 配 ` +
				`Storage=persistent，然后 systemctl restart systemd-journald`,
		})
	}
	item := logItem(logItemParams{
		Level:  LevelOK,
		Title:  `journald 日志占用 ` + humanBytes(st.Size),
		Detail: journalSizeDetail(st),
		Target: st.Dir,
		Advice: `体积正常；如担心长期增长可在 /etc/systemd/journald.conf 配 SystemMaxUse=1G`,
	})
	switch {
	case st.Size > JournalErrorBytes:
		item.Level = LevelError
		item.Advice = `立即清理：journalctl --vacuum-size=1G；再到 /etc/systemd/journald.conf 配 ` +
			`SystemMaxUse=1G 并重启 systemd-journald`
		item.Config = ConfigActionJournal // 面板内可直接配上限并清理
	case st.Size > JournalWarnBytes:
		item.Level = LevelWarning
		item.Advice = `journalctl --vacuum-size=1G 清理历史日志，并在 /etc/systemd/journald.conf 配 ` +
			`SystemMaxUse=1G 防止再次膨胀`
		item.Config = ConfigActionJournal
	}
	return item
}

// journalSizeDetail 持久目录的体积说明。
func journalSizeDetail(st journalState) string {
	return fmt.Sprintf(`%s 体积 %s（跨重启保留），阈值：超过 %s 提醒、超过 %s 告警`,
		journalPersistDir, humanBytes(st.Size), humanBytes(JournalWarnBytes), humanBytes(JournalErrorBytes))
}

// logItemParams 一条日志类体检项的内容（字段多，直接收进结构体，避免参数列表过长）。
type logItemParams struct {
	Level  string
	Title  string
	Detail string
	Target string
	Advice string
	Config string // 可配置动作 kind（面板内直接配置解决的项，见 types.go 的 kind 常量）
}

// logItem CategoryLog 体检项的简写（本文件所有项都属 log 类）。
func logItem(p logItemParams) *Item {
	return &Item{Category: CategoryLog, Level: p.Level, Title: p.Title, Detail: p.Detail, Target: p.Target, Advice: p.Advice, Config: p.Config}
}

// journalMountItem 日志本身不大，但所在分区使用率过高时把日志点成嫌疑人。
//
// 只在体积超过 512 MiB 时关联：几百 KB 的日志撑不起 80% 的使用率，硬扯上
// 关系就是误报。分区测不到（statfs 失败）时返回 nil，不下结论。
func journalMountItem(p *probe, st journalState) *Item {
	if st.Volatile || st.Size <= JournalMountMinBytes {
		return nil
	}
	stat, err := p.Statfs(journalMountPath)
	if err != nil || stat == nil || stat.Blocks == 0 {
		return nil
	}
	total := stat.Blocks * stat.BlockSize
	used := (stat.Blocks - stat.BlocksFree) * stat.BlockSize
	pct := percent(used, total)
	if pct < JournalMountWarnPercent {
		return nil
	}
	return logItem(logItemParams{
		Level: LevelWarning,
		Title: fmt.Sprintf(`%s 使用率 %.1f%%，journald 日志占 %s`, journalMountPath, pct, humanBytes(st.Size)),
		Detail: fmt.Sprintf(`%s 已用 %s / %s；%s 单目录就有 %s，是分区占用的主要来源之一`,
			journalMountPath, humanBytes(used), humanBytes(total), journalPersistDir, humanBytes(st.Size)),
		Target: journalPersistDir,
		Advice: `journalctl --vacuum-size=1G 先回收空间，再在 /etc/systemd/journald.conf 配 SystemMaxUse=1G（可同时配 SystemKeepFree=1G）`,
		Config: ConfigActionJournal,
	})
}

// journalConfItems /etc/systemd/journald.conf 的上限配置核对。
func journalConfItems(p *probe, st journalState) []*Item {
	if st.Volatile {
		return nil // 易失目录不落系统分区，配不配上限都不影响磁盘
	}
	text, err := p.ReadFile(journaldConfPath)
	switch {
	case err != nil:
		return []*Item{logItem(logItemParams{
			Level: LevelInfo,
			Title: `未检测到 systemd-journald，跳过此项`,
			Detail: fmt.Sprintf(`%s 不存在，按未安装 systemd-journald 处理（日志目录 %s 可能是别名或残留）`,
				journaldConfPath, journalPersistDir),
			Target: journaldConfPath,
		})}
	}
	if value := journalSystemMaxUse(text); strings.Compare(value, ``) != 0 {
		return []*Item{logItem(logItemParams{
			Level: LevelOK,
			Title: `journald 已配置日志上限`,
			Detail: fmt.Sprintf(`%s 中 SystemMaxUse=%s，超出后 journald 自动淘汰旧日志`,
				journaldConfPath, value),
			Target: journaldConfPath,
			Advice: `可保持现状；调整上限后执行 systemctl restart systemd-journald 生效`,
		})}
	}
	if st.Size <= JournalSysMaxAdviceBytes {
		return nil // 日志没过 1 GiB 就先别催，按默认策略留着不算问题
	}
	return []*Item{logItem(logItemParams{
		Level: LevelWarning,
		Title: `journald 未配置 SystemMaxUse`,
		Detail: fmt.Sprintf(`%s 中没有生效的 SystemMaxUse（被注释等同于未配），日志已有 %s，默认上限为所在分区的 10%%`,
			journaldConfPath, humanBytes(st.Size)),
		Target: journaldConfPath,
		Advice: `在 /etc/systemd/journald.conf 的 [Journal] 段写入 SystemMaxUse=1G，然后 systemctl restart systemd-journald；` +
			`立即回收空间用 journalctl --vacuum-size=1G`,
		Config: ConfigActionJournal,
	})}
}

// journalSystemMaxUse 取生效的 SystemMaxUse 取值（被注释掉的不算）。
//
// 只认首个非注释赋值：SystemMaxUse 只在 [Journal] 段与 journald.conf.d 里有效，
// 重复定义以先出现者为准。
func journalSystemMaxUse(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) || strings.HasPrefix(line, `;`) {
			continue
		}
		if key, value, found := strings.Cut(line, `=`); found &&
			strings.Compare(strings.TrimSpace(key), `SystemMaxUse`) == 0 && strings.Compare(strings.TrimSpace(value), ``) != 0 {
			return strings.TrimSpace(value)
		}
	}
	return ``
}
