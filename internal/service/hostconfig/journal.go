// Package hostconfig 宿主机配置域：把体检页发现的「该配却没配」落成面板内
// 可直接修改的配置项。
//
// 与 systemcheck 的边界：systemcheck 纯只读（采集与判定），本包只做「写」与
// 「生效」。当前收口 journald 日志体积上限一项；Docker 容器日志上限复用
// docker 服务既有的 daemon.json 配置接口，不经这里。所有动作只作用于面板
// 所在宿主机（体检明细表只展示本机结论，远程节点的明细不进这张表，配置
// 入口不会作用于远程节点）。
package hostconfig

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// journald 相关路径。上限写入 drop-in 而不是改发行版的 journald.conf：
// systemd 原生按字典序合并 conf.d，drop-in 覆盖主配置，发行版升级不会
// 覆盖面板的修改；删掉面板 drop-in 即恢复发行版默认策略。
const (
	journaldMainConf   = `/etc/systemd/journald.conf`
	journaldDropInDir  = `/etc/systemd/journald.conf.d`
	journaldDropInFile = journaldDropInDir + `/gopanel.conf`
	journaldSystemdDir = `/run/systemd/system` // systemd 在跑的标志（容器里通常没有）

	// journalPersistDir / journalVolatileDir 日志目录：先持久后易失，
	// 与体检侧（systemcheck/journal.go）同一口径。
	journalPersistDir  = `/var/log/journal`
	journalVolatileDir = `/run/log/journal`
)

// JournalConfig journald 日志上限的当前生效配置与占用（GET 返回）。
type JournalConfig struct {
	SystemMaxUse   string `json:"system_max_use"`   // 生效的日志上限（如 1G；空 = 未配置，默认为分区 10%）
	SystemKeepFree string `json:"system_keep_free"` // 生效的磁盘保留空间（如 1G；空 = 未配置）
	ConfFile       string `json:"conf_file"`        // SystemMaxUse 生效值的来源文件（便于展示「改哪儿」）
	Managed        bool   `json:"managed"`          // 面板 drop-in 是否存在（true = 上次是面板写的）
	Dir            string `json:"dir"`              // 命中的日志目录（空 = 未找到 journald 日志目录）
	Volatile       bool   `json:"volatile"`         // 命中的是 /run/log/journal（tmpfs，重启即丢）
	UsageBytes     uint64 `json:"usage_bytes"`      // 日志目录体积（0 = 未测得）
	Usage          string `json:"usage"`            // 人类可读体积（未测得为空）
}

// JournalSaveInput 保存 journald 上限的入参。
type JournalSaveInput struct {
	SystemMaxUse   string // 日志上限（如 1G / 512M / infinity）；必填
	SystemKeepFree string // 磁盘最小保留空间（如 1G）；空 = 不配置
	Vacuum         bool   // 保存后立即按新上限清理历史日志（journalctl --vacuum-size）
}

// JournalConfigGet 读取当前生效的 journald 上限与日志占用。
//
// 生效值按 systemd 的合并口径逐键读取：/etc/systemd/journald.conf 之后按
// 字典序合并 conf.d/*.conf，后出现的赋值覆盖先出现的（vendor 目录的默认值
// 几乎全是注释，这里不读 /usr/lib 与 /run，避免把「面板可见的配置」复杂化）。
// 日志占用测不到（du 不可用 / 目录不存在）不视为错误，原样返回空值。
func JournalConfigGet() *JournalConfig {
	cfg := &JournalConfig{}
	sources := append([]string{journaldMainConf}, journaldDropInPaths()...)
	for _, path := range sources {
		maxUse, keepFree, ok := readJournalConf(path)
		if !ok {
			continue
		}
		if strings.Compare(maxUse, ``) != 0 {
			cfg.SystemMaxUse = maxUse
			cfg.ConfFile = path // 展示口径跟 SystemMaxUse（配置的主角）走
		}
		if strings.Compare(keepFree, ``) != 0 {
			cfg.SystemKeepFree = keepFree
		}
		if strings.Compare(path, journaldDropInFile) == 0 {
			cfg.Managed = true // 面板写过这份 drop-in 即视为托管
		}
	}
	cfg.Dir, cfg.Volatile, cfg.UsageBytes = probeJournalUsage()
	if cfg.UsageBytes > 0 {
		cfg.Usage = humanSize(cfg.UsageBytes)
	}
	return cfg
}

// journaldDropInPaths 列出 /etc/systemd/journald.conf.d 下的 drop-in（字典序，
// 与 systemd 的合并顺序一致）。目录不存在返回空。
func journaldDropInPaths() []string {
	entries, err := os.ReadDir(journaldDropInDir)
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), `.conf`) {
			continue
		}
		paths = append(paths, filepath.Join(journaldDropInDir, e.Name()))
	}
	sort.Strings(paths)
	return paths
}

// readJournalConf 从单个配置文件提取 SystemMaxUse 与 SystemKeepFree 的赋值
// （各取最后一次非注释赋值）；ok 表示文件可读。
func readJournalConf(path string) (maxUse, keepFree string, ok bool) {
	// #nosec G304 -- 路径来自固定的 systemd 配置目录
	f, err := os.Open(path)
	if err != nil {
		return ``, ``, false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) || strings.HasPrefix(line, `;`) {
			continue
		}
		key, value, found := strings.Cut(line, `=`)
		if !found {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if strings.Compare(value, ``) == 0 {
			continue // 空赋值等同于未配
		}
		switch key {
		case `SystemMaxUse`:
			maxUse = value
		case `SystemKeepFree`:
			keepFree = value
		}
	}
	return maxUse, keepFree, true
}

// probeJournalUsage 测量 journald 日志目录体积：先持久后易失（同一体积不重复
// 计），返回命中的目录与字节数；测不到返回空串与 0。
func probeJournalUsage() (dir string, volatile bool, bytes uint64) {
	for _, d := range []string{journalPersistDir, journalVolatileDir} {
		if _, err := os.Stat(d); err != nil {
			continue
		}
		return d, strings.Compare(d, journalVolatileDir) == 0, duBytes(d)
	}
	return ``, false, 0
}

// duBytes 用 du -sb 取目录字节数（命令不可用 / 输出异常返回 0）。
func duBytes(dir string) uint64 {
	out, err := execOutput(`du`, `-sb`, dir)
	if err != nil {
		return 0
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return 0
	}
	n, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// humanSize 字节数的人类可读展示（1024 进制，KiB 系）。
func humanSize(n uint64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatUint(n, 10) + ` B`
	}
	units := []string{`KiB`, `MiB`, `GiB`, `TiB`, `PiB`}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit && exp < len(units)-1; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.2f %s`, float64(n)/float64(div), units[exp])
}
