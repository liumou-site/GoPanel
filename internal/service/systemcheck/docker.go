// docker.go 容器运行时体检：数据目录落在哪块盘、吃了多少空间、容器日志有没有上限。
//
// 为什么单列一类：Docker 默认把镜像、容器层、卷全塞进 /var/lib/docker，
// 而它默认跟着根分区。容器一多，最先被写满的是系统分区——满了之后日志写不进、
// 数据库报错、包管理器装不上东西，症状看起来和 Docker 毫无关系。
//
// 两项前提降低噪音：没装 Docker 不产出任何条目；单分区机器不判位置
// （没有第二块盘可放，「在系统盘」是唯一解，报出来只会让人以为要加盘才能消掉）。
package systemcheck

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// Docker 相关固定路径与阈值。
const (
	dockerDaemonFile   = `/etc/docker/daemon.json` // Docker 守护进程配置
	dockerDefaultRoot  = `/var/lib/docker`         // 未配 data-root 时的默认数据目录
	dockerMaxRootBytes = 50 << 30                  // 数据目录超过 50 GiB 提醒（镜像层堆积的典型量级）
	dockerLogWarnBytes = 1 << 30                   // 容器日志占用超过 1 GiB 提醒
)

// daemonConfig /etc/docker/daemon.json 中本包关心的字段。
type daemonConfig struct {
	DataRoot  string `json:"data-root"`  // 数据目录（19.03 起取代 graph）
	LogDriver string `json:"log-driver"` // 默认日志驱动
	LogOpts   struct {
		MaxSize string `json:"max-size"` // 单文件上限（单位 m / g）
	} `json:"log-opts"`
}

// checkDocker 生成容器类体检项（未装 Docker 时返回空切片）。
func checkDocker(p *probe, mounts []mountEntry) []*Item {
	if !dockerInstalled(p) {
		return []*Item{}
	}
	cfg, cfgItem := loadDaemonConfig(p)
	root := dockerRootDir(p, cfg)
	// 一条坏配置不该让整类失声：解析失败时仍按默认值往下判位置与用量。
	return appendItem(nil, cfgItem,
		dockerRootItem(root, mounts),
		dockerUsageItem(p, root),
		dockerLogItem(p, root),
		dockerLogOptItem(cfg, cfgItem != nil))
}

func appendItem(items []*Item, add ...*Item) []*Item {
	for _, item := range add {
		if item != nil {
			items = append(items, item)
		}
	}
	return items
}

// dockerInstalled Docker 是否装在这台机器上。
//
// 三个判据任取其一：数据目录已存在、docker 命令在 PATH、docker info 有输出。
// 三者都可能单独失效：只装了命令行没跑过（无目录）、
// rootless 前缀不在 PATH（有目录）、受限用户跑不了 info（命令在）。
func dockerInstalled(p *probe) bool {
	if _, err := p.ReadDir(dockerDefaultRoot); err == nil {
		return true
	}
	if p.LookPath(`docker`) {
		return true
	}
	return strings.TrimSpace(p.Run(`docker`, `info`)) != ``
}

// loadDaemonConfig 读并解析 daemon.json。
//
// 第二项是「解析失败」这条体检项（文件不存在属正常，返回 nil），
// 同时返回零值配置让调用方继续判位置与用量。
func loadDaemonConfig(p *probe) (daemonConfig, *Item) {
	var cfg daemonConfig
	text, err := p.ReadFile(dockerDaemonFile)
	if err != nil || strings.TrimSpace(text) == `` {
		return cfg, nil
	}
	if err := json.NewDecoder(bytes.NewBufferString(text)).Decode(&cfg); err != nil {
		return daemonConfig{}, &Item{
			Category: CategoryDocker,
			Level:    LevelWarning,
			Title:    `Docker 配置 daemon.json 无法解析`,
			Detail:   fmt.Sprintf(`%s 不是合法 JSON（%v）；Docker 启动会因此失败，或直接忽略整份配置`, dockerDaemonFile, err),
			Target:   dockerDaemonFile,
			Advice:   `按 JSON 语法修正（注意结尾逗号、注释、重复键）后重启 docker；data-root 与 log-opts 都靠它生效`,
		}
	}
	return cfg, nil
}

// dockerRootDir 数据目录：daemon.json 的 data-root 优先，否则 Docker 默认值。
//
// docker info 的 DockerRootDir 作交叉验证：它需要 daemon 在跑且当前用户能访问
// socket，拿不到时不影响结论；拿到时以它为准（配置改了没重载时它说的是实话）。
func dockerRootDir(p *probe, cfg daemonConfig) string {
	root := strings.TrimSpace(cfg.DataRoot)
	if root == `` {
		root = dockerDefaultRoot
	}
	if live := strings.TrimSpace(p.Run(`docker`, `info`, `--format`, `{{.DockerRootDir}}`)); live != `` {
		root = live
	}
	return normalizeMount(root)
}

// dockerRootItem 数据目录位置判定（本类最核心的一条）。
func dockerRootItem(root string, mounts []mountEntry) *Item {
	if countDataPartitions(mounts) < 2 {
		return &Item{
			Category: CategoryDocker,
			Level:    LevelInfo,
			Title:    `单分区环境，Docker 数据目录无需迁移`,
			Detail:   fmt.Sprintf(`数据目录 %s 所在机器只有一块盘 / 一个分区，没有第二块盘可放，跳过「是否落在系统盘」判定`, root),
			Target:   root,
		}
	}
	holder, ok := mountOfPath(root, mounts)
	if !ok {
		return &Item{
			Category: CategoryDocker,
			Level:    LevelInfo,
			Title:    `Docker 数据目录归属无法判定`,
			Detail:   fmt.Sprintf(`未能把 %s 对应到 /proc/mounts 里的挂载点（路径可能尚未创建），本次跳过位置判定`, root),
			Target:   root,
		}
	}
	if normalizeMount(holder.Path) == `/` {
		return &Item{
			Category: CategoryDocker,
			Level:    LevelWarning,
			Title:    fmt.Sprintf(`Docker 数据目录 %s 落在系统盘`, root),
			Detail:   fmt.Sprintf(`数据目录位于根分区 %s（%s），镜像、容器层与卷都写进系统分区，容器一多就把根分区写满`, holder.Path, holder.Device),
			Target:   root,
			Advice:   `迁到独立数据盘：停 docker → rsync -a /var/lib/docker/ 到新盘 → daemon.json 配 "data-root": "/data/docker" → 启动后用 docker info 核对 DockerRootDir`,
		}
	}
	return &Item{
		Category: CategoryDocker,
		Level:    LevelOK,
		Title:    fmt.Sprintf(`Docker 数据目录在独立分区 %s`, normalizeMount(holder.Path)),
		Detail:   fmt.Sprintf(`数据目录 %s → 挂载点 %s（%s，%s）`, root, normalizeMount(holder.Path), holder.Device, holder.FSType),
		Target:   root,
	}
}

// dockerUsageItem 数据目录体积与所在分区使用率。
//
// 体积用 du -sb：一次遍历就知道镜像层总量，比 statfs 更贴题
// （分区使用率含别的目录，说不清是不是 Docker 吃掉的）。du 失败降级为提示，不把 0 当正常。
func dockerUsageItem(p *probe, root string) *Item {
	if _, err := p.ReadDir(root); err != nil {
		return nil // 目录还没生成（装而未用）：没有体积可测，也不必误导
	}
	size, err := parseDuBytes(p.Run(`du`, `-sb`, root))
	if err != nil {
		return &Item{
			Category: CategoryDocker,
			Level:    LevelInfo,
			Title:    `Docker 数据目录体积无法测量`,
			Detail:   fmt.Sprintf(`%s 存在，但 du 未返回可用结果（可能缺 du 命令或权限不足），本次不判体积`, root),
			Target:   root,
		}
	}
	detail := fmt.Sprintf(`%s 占 %s`, root, humanBytes(size))
	level, advice := LevelOK, ``
	if size > dockerMaxRootBytes {
		level = LevelWarning
		advice = `清理无用镜像与停止的容器（docker image prune -a / docker system prune），并确认数据目录不在系统盘`
	}
	// 分区使用率与 disk 类同口径：Docker 吃满分区时 disk 类也在报，这里补归因。
	if holder, ok := mountOfPath(root, p.Mounts()); ok {
		if stat, err := p.Statfs(holder.Path); err == nil && stat != nil && stat.Blocks > 0 {
			used := (stat.Blocks - stat.BlocksFree) * stat.BlockSize
			pct := percent(used, stat.Blocks*stat.BlockSize)
			detail += fmt.Sprintf(`；所在分区 %s 已用 %.1f%%`, normalizeMount(holder.Path), pct)
			if pct >= DiskWarnPercent && level != LevelWarning {
				level = LevelWarning
				advice = `Docker 数据所在分区使用率偏高，先清镜像与容器日志，必要时迁移 data-root`
			}
		}
	}
	if level != LevelOK {
		return &Item{Category: CategoryDocker, Level: level, Title: fmt.Sprintf(`Docker 数据目录占用 %s`, humanBytes(size)), Detail: detail, Target: root, Advice: advice}
	}
	return &Item{Category: CategoryDocker, Level: LevelOK, Title: fmt.Sprintf(`Docker 数据目录占用正常（%s）`, humanBytes(size)), Detail: detail, Target: root}
}

// dockerLogItem 容器日志目录整体占用。
//
// 逐文件 du 代价高且收益有限，只测 containers 整体：超过 1 GiB 说明日志已在
// 无限制地涨，这与 daemon.json 缺 log-opts 是同一件事的两个证据。
func dockerLogItem(p *probe, root string) *Item {
	logDir := path.Join(root, `containers`)
	size, err := parseDuBytes(p.Run(`du`, `-sb`, logDir))
	if err != nil || size <= dockerLogWarnBytes {
		return nil
	}
	return &Item{
		Category: CategoryDocker,
		Level:    LevelWarning,
		Title:    fmt.Sprintf(`Docker 容器日志占用 %s`, humanBytes(size)),
		Detail:   fmt.Sprintf(`%s 已占 %s，容器 json 日志未限大小时会一直涨到分区写满`, logDir, humanBytes(size)),
		Target:   logDir,
		Advice:   `配 daemon.json 的 "log-opts": {"max-size": "100m", "max-file": "3"} 后重建容器；现存大日志可 truncate -s 0 对应 *-json.log 释放空间`,
	}
}

// dockerLogOptItem daemon.json 缺日志上限的提示（broken 为真时不判字段）。
//
// 为什么必须报：镜像层至少看得见增长，而容器 stdout 的 json 日志默认**无上限**，
// 一个话痨容器几天就能写满分区——这是仅次于数据目录的第二大原因。
// 非 json-file / local 驱动自带轮转机制，不配置也不必然失控，故跳过。
func dockerLogOptItem(cfg daemonConfig, broken bool) *Item {
	if broken || strings.TrimSpace(cfg.LogOpts.MaxSize) != `` {
		return nil
	}
	if driver := strings.TrimSpace(cfg.LogDriver); driver != `` && driver != `json-file` && driver != `local` {
		return nil
	}
	return &Item{
		Category: CategoryDocker,
		Level:    LevelInfo,
		Title:    `Docker 容器日志未限制大小`,
		Detail:   `daemon.json 未配置 log-opts.max-size，容器 stdout/stderr 的 json 日志默认无上限，单个容器可长到几十 GB 并写满分区`,
		Target:   dockerDaemonFile,
		Advice:   `在 daemon.json 加 "log-opts": {"max-size": "100m", "max-file": "3"}（仅对新建容器生效，存量容器需重建）`,
	}
}

// countDataPartitions 统计「真正放数据」的分区数量。
//
// 排除伪文件系统与启动链路分区（/boot、ESP、swap）：它们各占一个挂载点，
// 但都放不了 Docker 数据，算进来会让单盘机器被误判成「有多块盘」。
func countDataPartitions(mounts []mountEntry) int {
	count := 0
	for _, m := range mounts {
		if pseudoFS[m.FSType] || isPseudoDevice(m.Source) || m.FSType == `swap` {
			continue
		}
		switch strings.ToLower(normalizeMount(m.Path)) {
		case `/boot`, `/boot/efi`, `/efi`:
			continue
		}
		count++
	}
	return count
}

// mountOfPath 找出路径归属的挂载点（最长前缀匹配）。
//
// 路径可能还不存在（Docker 装上但没启动过），此时沿父目录上溯；
// 都不匹配返回 false，让调用方按「判定不了」处理，而不是当成根分区误报。
func mountOfPath(target string, mounts []mountEntry) (mountEntry, bool) {
	probePath := normalizeMount(target)
	for probePath != `` && probePath != `.` && probePath != `/` {
		var best mountEntry
		bestLen := -1
		for _, m := range mounts {
			mount := normalizeMount(m.Path)
			if !pathWithin(probePath, mount) || len(mount) <= bestLen {
				continue
			}
			best, bestLen = m, len(mount)
		}
		if bestLen >= 0 {
			return best, true
		}
		probePath = normalizeMount(path.Dir(probePath))
	}
	for _, m := range mounts {
		if normalizeMount(m.Path) == `/` {
			return m, true
		}
	}
	return mountEntry{}, false
}

func pathWithin(p, mount string) bool {
	if mount == `/` {
		return strings.HasPrefix(p, `/`)
	}
	return p == mount || strings.HasPrefix(p, mount+`/`)
}

// parseDuBytes 解析 `du -sb` 输出的首列字节数（拿不到返回错误）。
func parseDuBytes(out string) (uint64, error) {
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) == 0 {
		return 0, fmt.Errorf(`du 无输出`)
	}
	return strconv.ParseUint(fields[0], 10, 64)
}
