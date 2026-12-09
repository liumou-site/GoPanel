// store_binary_systemd.go 二进制类型应用（type = binary）的 systemd 底座：
// 单元名换算、单元文件路径、systemctl / journalctl 的统一封装。
//
// 从 store_binary.go 拆出（单文件行数门禁 300 行）：拆开的是「怎么跟 systemd
// 说话」这层，安装执行链路仍留在 store_binary.go，卸载见 store_binary_uninstall.go。
package service

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// 二进制应用 systemd 管理常量
const (
	storeBinaryUnitDir   = `/etc/systemd/system` // 单元文件目录
	storeBinaryUnitPref  = `gopanel-`            // 单元名前缀（避免与其他服务冲突）
	storeBinaryBinLink   = `/usr/local/bin`      // PATH 软链接目录
	storeDownloadTimeout = 600                   // 下载超时（秒）
	storeExtractTimeout  = 300                   // 解压超时（秒）
	storeSystemdTimeout  = 60                    // systemctl / journalctl 超时（秒）
)

// storeUnitNameRe 单元名合法字符：systemd 要求字母数字与 . _ -（不含 /）
var storeUnitNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// safeStoreUnitName 把应用标识换算为安全的 systemd 单元名（含 .service 后缀）。
// 非法字符折叠为 -，结果恒为单级文件名（无 /），杜绝命令注入与路径穿越。
func safeStoreUnitName(ident string) string {
	name := storeUnitNameRe.ReplaceAllString(strings.TrimSpace(ident), `-`)
	name = strings.Trim(name, `.-`)
	// 连续点折叠为单个连字符：单元名保留 . 无意义且 `..` 有路径穿越味道，
	// 统一折叠避免命名歧义（如 a/b..c → a-b-c）
	name = strings.ReplaceAll(name, `..`, `-`)
	if strings.Compare(name, ``) == 0 {
		name = `app`
	}
	return storeBinaryUnitPref + name + `.service`
}

// storeBinaryUnitFile 单元文件落盘绝对路径
func storeBinaryUnitFile(ident string) string {
	return filepath.Join(storeBinaryUnitDir, safeStoreUnitName(ident))
}

// firstNonEmpty 返回第一个非空字符串（命令错误优先用输出诊断，其次用错误原文）
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.Compare(strings.TrimSpace(v), ``) != 0 {
			return v
		}
	}
	return ``
}

// storeSystemctl 执行 systemctl（统一超时与错误封装）
func storeSystemctl(args ...string) (string, error) {
	res := gcsexec.Run(storeSystemdTimeout, `systemctl`, args...)
	if res.Err != nil {
		return res.Output, fmt.Errorf(`systemctl %s 失败: %s`, strings.Join(args, ` `),
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return res.Output, nil
}

// storeSystemctlInTask 在任务里执行 systemctl：完整命令进任务记录、输出进任务日志。
// 二进制应用的安装动作全是「写单元 + systemd 拉起」，事后排障第一句永远是
// 「到底执行了哪条 systemctl」—— 所以这里不再用不回显的 storeSystemctl。
func storeSystemctlInTask(ctx context.Context, r *tasksvc.Runner, args ...string) (string, error) {
	res := r.Exec(ctx, storeSystemdTimeout, `systemctl`, args...)
	if res.Err != nil {
		return res.Output, fmt.Errorf(`%s 失败: %s`, tasksvc.CommandText(`systemctl`, args...),
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return res.Output, nil
}

// storeSystemdActive 查询服务运行状态：active → running、activating →
// starting（崩溃重启退避中，卡片显示「启动中」）、inactive → stopped、
// failed → failed，探针异常等其余情况 → unknown
func storeSystemdActive(unit string) string {
	res := gcsexec.Run(storeSystemdTimeout, `systemctl`, `is-active`, unit)
	switch strings.TrimSpace(res.Output) {
	case `active`:
		return `running`
	case `activating`:
		return `starting`
	case `inactive`:
		return `stopped`
	case `failed`:
		return `failed`
	default:
		return `unknown`
	}
}

// storeJournalctl 读取服务日志（journalctl -u，--no-pager 防止分页挂起）
func storeJournalctl(unit string, tail int, since string, timestamps bool) (string, error) {
	args := []string{`-u`, unit, `-n`, fmt.Sprintf(`%d`, tail), `--no-pager`}
	if strings.Compare(since, ``) != 0 && strings.Compare(since, `all`) != 0 {
		args = append(args, `--since`, since)
	}
	if timestamps {
		args = append(args, `--timestamps`)
	}
	res := gcsexec.Run(storeSystemdTimeout, `journalctl`, args...)
	if res.Err != nil {
		return res.Output, fmt.Errorf(`journalctl 读取服务日志失败: %s`,
			firstNonEmpty(strings.TrimSpace(res.Output), res.Err.Error()))
	}
	return res.Output, nil
}
