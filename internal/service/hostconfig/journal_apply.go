// journal_apply.go journald 上限的保存与生效：drop-in 落盘 → 立即清理 → 重启。
//
// 顺序不能反：vacuum 用的是显式参数（与新上限无关），先清理能在重启前就
// 释放空间；restart 让 journald 按新 drop-in 生效。写盘失败不会走到重启
// —— 半生效状态（文件写了服务没重启）只影响「何时生效」，不影响正确性。
package hostconfig

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// sizeValueRE 合法的 systemd 容量字面量：数字（可带小数）+ 可选单位
// （K/M/G/T 与 iB/B 变体，大小写无关），或 infinity（不设上限）。
var sizeValueRE = regexp.MustCompile(`(?i)^(\d+(\.\d+)?\s*([kmgt](i?b)?)?|infinity)$`)

// sizeMinBytes 上限的下限：1 MiB。配得更小会让 journald 几乎不保留任何
// 历史日志，属于误操作而非运维策略，直接拦下。
const sizeMinBytes = 1 << 20

// validateSize 校验并归一化容量字面量（去空白；大写单位）。
// systemd 的 size 解析后缀大小写敏感，只认 K/M/G/T（1024 进制），
// 归一化后要能同时用于 journald.conf 的键值和 journalctl --vacuum-size。
func validateSize(raw string, required bool) (string, error) {
	value := strings.TrimSpace(raw)
	if strings.Compare(value, ``) == 0 {
		if required {
			return ``, fmt.Errorf(`容量值不能为空（如 1G / 512M / infinity）`)
		}
		return ``, nil
	}
	if !sizeValueRE.MatchString(value) {
		return ``, fmt.Errorf(`容量值不合法（示例：1G / 512M / 10G / infinity）: %s`, value)
	}
	if strings.EqualFold(value, `infinity`) {
		return `infinity`, nil
	}
	if bytes := sizeToBytes(value); bytes < sizeMinBytes {
		return ``, fmt.Errorf(`容量值过小（至少 1M，过小会让 journald 不保留历史日志）: %s`, value)
	}
	return systemdSizeLiteral(value), nil
}

// systemdSizeLiteral 把已校验的容量字面量转成 systemd 可解析形态。
// systemd 的 parse_size 后缀大小写敏感，只认 K/M/G/T/P/E（1024 进制），
// 小写后缀（如 2g）与 iB 变体（如 2GiB）都会被拒；这里统一成大写单字母
// 单位，infinity 是 journald 特有的无上限字面量，原样保留。
func systemdSizeLiteral(value string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(value), ``))
	if strings.Compare(normalized, `infinity`) == 0 {
		return normalized
	}
	idx := strings.IndexAny(normalized, `kmgt`)
	if idx < 0 {
		return normalized // 裸字节数
	}
	return normalized[:idx] + strings.ToUpper(normalized[idx:idx+1])
}

// sizeToBytes 容量字面量换算成字节数（K=1024，G=1024³；已通过正则校验）。
func sizeToBytes(value string) uint64 {
	normalized := strings.ToLower(strings.Join(strings.Fields(value), ``))
	mult := uint64(1)
	if idx := strings.IndexAny(normalized, "kmgtb"); idx >= 0 {
		switch normalized[idx] {
		case 'k':
			mult = 1 << 10
		case 'm':
			mult = 1 << 20
		case 'g':
			mult = 1 << 30
		case 't':
			mult = 1 << 40
		}
		normalized = normalized[:idx]
	}
	num, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return 0
	}
	return uint64(num * float64(mult))
}

// JournalSave 保存 journald 上限并生效：
//  1. 校验容量字面量（非法值不落盘 —— drop-in 一旦写入非法值，journald 会
//     忽略该键继续用默认策略，用户却以为已经配好）；
//  2. 写面板 drop-in（独立目录，发行版升级不覆盖，删文件即恢复默认）；
//  3. 可选按新上限立即清理历史日志（journalctl --vacuum-size）；
//  4. 重启 systemd-journald 使 drop-in 生效。
//
// 非 systemd 宿主（容器）直接拒绝：重启 systemctl 会失败，与其让步骤报
// 半截错误，不如在入口说明原因。
func JournalSave(in JournalSaveInput) error {
	if _, err := os.Stat(journaldSystemdDir); err != nil {
		return fmt.Errorf(`未检测到 systemd（%s 不存在）：journald 上限配置仅在 systemd 宿主上可用`, journaldSystemdDir)
	}
	maxUse, err := validateSize(in.SystemMaxUse, true)
	if err != nil {
		return fmt.Errorf(`日志上限不合法: %w`, err)
	}
	keepFree, err := validateSize(in.SystemKeepFree, false)
	if err != nil {
		return fmt.Errorf(`磁盘保留空间不合法: %w`, err)
	}
	if err := writeJournalDropIn(journaldDropInFile, maxUse, keepFree); err != nil {
		return err
	}
	// infinity 是「不设上限」，没有可按之清理的目标体积，journalctl 也不
	// 接受它作为 vacuum-size；跳过清理，配置与重启照常执行。
	var vacuumErr error
	if in.Vacuum && strings.Compare(maxUse, `infinity`) != 0 {
		if out, err := execOutput(`journalctl`, `--vacuum-size=`+maxUse); err != nil {
			// 清理失败不阻断重启：上限已落盘，重启后 journald 会按新上限淘汰旧日志
			vacuumErr = fmt.Errorf(`清理历史日志失败（journalctl 输出：%s）：%w`, strings.TrimSpace(out), err)
		}
	}
	if err := restartJournald(); err != nil {
		return err
	}
	if vacuumErr != nil {
		return fmt.Errorf(`上限已写入并生效，但%s`, vacuumErr)
	}
	return nil
}

// writeJournalDropIn 写面板代管的 journald drop-in（目录 0750 / 文件 0600：
// journald 以 root 运行可读，其它用户无需访问，从紧设置）。SystemKeepFree
// 未配置时不写该键 —— 留空键等同于默认值，写了反而让「没配」看起来像
// 「配了」。path 独立成参便于单测落到临时目录验证内容。
func writeJournalDropIn(path, maxUse, keepFree string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf(`创建 journald drop-in 目录失败: %w`, err)
	}
	var b strings.Builder
	b.WriteString(`# 由 GoPanel 写入（体检页「去配置」）：journald 日志体积上限。\n`)
	b.WriteString(`# 删除本文件并执行 systemctl restart systemd-journald 可恢复发行版默认策略。\n`)
	b.WriteString(`[Journal]\n`)
	b.WriteString(`SystemMaxUse=` + maxUse + `\n`)
	if strings.Compare(keepFree, ``) != 0 {
		b.WriteString(`SystemKeepFree=` + keepFree + `\n`)
	}
	// #nosec G304 -- 路径为固定的 drop-in 常量路径（测试传入临时路径）
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return fmt.Errorf(`写入 journald drop-in 失败: %w`, err)
	}
	return nil
}

// restartJournald 重启 systemd-journald 使 drop-in 生效。
func restartJournald() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := execContext(ctx, `systemctl`, `restart`, `systemd-journald`); err != nil {
		return gcsexec.ErrorWithOutput(
			fmt.Errorf(`重启 systemd-journald 失败（可用 systemctl status systemd-journald 排查）: %w`, err), out)
	}
	return nil
}
