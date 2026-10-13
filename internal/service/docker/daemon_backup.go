// daemon_backup.go daemon.json 的备份与还原。
//
// 为什么单独成文件：重启 Docker 是「改配置 → 生效」这条链路上唯一不可回退的
// 一步。daemon.json 里少一个逗号、多一个不存在的字段，systemctl restart 之后
// 得到的不是「配置没生效」而是「Docker 起不来、全机容器停摆」。把备份/还原
// 从重启流程里拆出来，是为了让「回退」这件事本身可读、可测、可复用 ——
// 它跟「怎么重启」无关，只跟「配置文件的上一版长什么样」有关。

package docker

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// 守护进程配置备份相关常量。
const (
	// daemonBackupDirName 备份目录名（与 daemon.json 同级的备份子目录）
	daemonBackupDirName = `daemon.json.d`
	// daemonBackupKeep 备份保留份数（超出后删最旧）
	daemonBackupKeep = 20
	// daemonBackupSuffix 备份文件后缀
	daemonBackupSuffix = `.json`
)

// daemonBackup 一份 daemon.json 备份。
type daemonBackup struct {
	// Path 备份文件绝对路径
	Path string
	// Existed 备份时 daemon.json 是否存在（不存在时备份的是「什么都没有」这个事实）
	Existed bool
	// source 备份的来源路径（还原时写回的目标）
	source string
}

// backupDaemonJSON 备份当前 daemon.json，返回可还原的备份句柄。
//
// daemon.json 本来就不存在（全新安装）时不写空文件，而是记下「不存在」这一
// 事实 —— 还原时删掉新写的文件，比留一个空 JSON 更贴近重启前的现场。
// 备份失败不阻断流程：调用方会把「备份不可用」写进结果，交由用户判断。
func backupDaemonJSON() (*daemonBackup, error) {
	return backupDaemonJSONAt(daemonJSONPath())
}

// backupDaemonJSONAt 备份指定路径的 daemon.json（路径注入便于单测与跨环境复用）。
func backupDaemonJSONAt(path string) (*daemonBackup, error) {
	// #nosec G304 -- 路径由调用方给定（生产固定 daemon.json 常量路径）
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			logger.Info(`daemon.json 不存在，重启前记录「无配置」状态`, zap.String(`path`, path))
			return &daemonBackup{Existed: false, source: path}, nil
		}
		return nil, fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	dir := filepath.Join(filepath.Dir(path), daemonBackupDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf(`创建备份目录失败: %w`, err)
	}
	file := filepath.Join(dir, time.Now().Format(`20060102-150405.000`)+daemonBackupSuffix)
	// #nosec G703 -- 路径 = 固定备份目录（daemon.json 同级）+ 本包生成的时间戳名
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		return nil, fmt.Errorf(`写入备份文件失败: %w`, err)
	}
	pruneDaemonBackups(dir)
	logger.Info(`daemon.json 已备份`, zap.String(`backup`, file))
	return &daemonBackup{Path: file, Existed: true, source: path}, nil
}

// restoreDaemonJSON 用备份还原 daemon.json（备份时不存在则删除现文件）。
func restoreDaemonJSON(b *daemonBackup) error {
	return restoreDaemonJSONTo(b, daemonJSONPath())
}

// restoreDaemonJSONTo 用备份还原指定路径的 daemon.json。
func restoreDaemonJSONTo(b *daemonBackup, path string) error {
	if b == nil {
		return fmt.Errorf(`没有可用的 daemon.json 备份`)
	}
	if !b.Existed {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf(`移除 daemon.json 失败: %w`, err)
		}
		logger.Warn(`daemon.json 已还原为「不存在」（重启前本就无此文件）`, zap.String(`path`, path))
		return nil
	}
	// #nosec G304 -- 备份路径由本包生成（固定备份目录 + 时间戳名）
	raw, err := os.ReadFile(b.Path)
	if err != nil {
		return fmt.Errorf(`读取备份文件失败: %w`, err)
	}
	// #nosec G703 -- 还原目标为 daemon.json 常量路径（生产固定，测试注入 t.TempDir）
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf(`还原 daemon.json 失败: %w`, err)
	}
	logger.Warn(`daemon.json 已从备份还原`, zap.String(`path`, path), zap.String(`backup`, b.Path))
	return nil
}

// describeDaemonBackup 备份的一句话描述（写进结果详情，供用户核对文件）。
func describeDaemonBackup(b *daemonBackup) string {
	if b == nil {
		return `未备份（备份失败或未执行）`
	}
	if !b.Existed {
		return `重启前无 daemon.json（还原时将移除该文件）`
	}
	return b.Path
}

// pruneDaemonBackups 只保留最近 daemonBackupKeep 份备份（按文件名倒序）。
// 清理失败不报错：备份堆积只是磁盘问题，不该反过来影响重启流程。
func pruneDaemonBackups(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), daemonBackupSuffix) {
			names = append(names, e.Name())
		}
	}
	if len(names) <= daemonBackupKeep {
		return
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, name := range names[daemonBackupKeep:] {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// verifyDaemonJSON 预检 daemon.json 是否可被 Docker 接受（重启前的最后一道闸）。
//
// 判两件**能确定**的事，都不必等重启之后才暴露：
//   - 文件存在时必须是合法 JSON 对象 —— 「改配置导致 Docker 起不来」里最常见的一种；
//   - 字段组合不能让 dockerd 拒绝启动（如开 IPv6 却没填地址池）—— 手写、
//     或由旧版面板写下的文件都可能踩中，重启前先拦一道比事后还原便宜。
//
// 这里**不追求穷尽** dockerd 的全部启动检查：读不到的、依赖宿主环境的一律不猜，
// 交给「重启失败自动还原」兜底。只拦那些从文件本身就能确定会挂的组合。
func verifyDaemonJSON() error {
	return validateDaemonJSONFile(daemonJSONPath())
}

// validateDaemonJSONFile 校验指定文件：不存在视为通过（默认配置），
// 存在则必须是合法 JSON 对象，且字段组合不能把 dockerd 写死。
//
// 重启前预检（daemon_precheck.go）与备份/还原单测共用这一份判断：
// 语法错误不必等重启之后才暴露 —— 这是「改配置导致 Docker 起不来」里
// 最常见的一种，且完全可以在面板里当场给出结论。
func validateDaemonJSONFile(path string) error {
	// #nosec G304 -- 路径为固定的 daemon.json 常量路径
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf(`读取 daemon.json 失败: %w`, err)
	}
	if err := validateDaemonJSONContent(raw); err != nil {
		return fmt.Errorf(`daemon.json 不是合法的 JSON，Docker 将无法启动: %w`, err)
	}
	return validateDaemonJSONCombination(raw)
}

// validateDaemonJSONCombination 校验文件里的字段组合会不会让 dockerd 拒绝启动。
//
// 复用配置写入那一套口径（validateIPv6Combination）：同一份文件，无论是在
// 面板里改的还是手写的，判断标准应当一致。解析失败时**放行**——语法问题
// 已经由 validateDaemonJSONContent 报过，这里不重复报同一件事。
func validateDaemonJSONCombination(raw []byte) error {
	var rawMap map[string]any
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil
	}
	cfg := parseDaemonConfig(rawMap)
	readDockerIPv6(rawMap, cfg)
	if err := validateIPv6Combination(cfg); err != nil {
		return fmt.Errorf(`daemon.json 的配置组合会让 Docker 无法启动: %w`, err)
	}
	return nil
}
