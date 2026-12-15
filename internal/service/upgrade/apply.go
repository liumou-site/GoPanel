// apply.go 「待替换升级包」的落地：把 GoPanel.update 换成正式程序。
//
// 调用时机有两类（服务已安装 / 已运行环境的两条更新路径）：
//   - 启动编排最早期（ApplyPendingAndRestart）：无论重启来自面板 API 还是
//     systemctl restart，落盘替换完成后原地 exec 加载新程序映像，一次重启即生效；
//   - 面板内重启（restart.go RestartProcess）：先替换再 exec，同样一次生效。
//
// 替换发生在业务逻辑加载之前，失败不影响后续启动流程（保留升级包便于人工处理）。
package upgrade

import (
	"strings"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	datashare "cnb.cool/liumou178/GoPanel/internal/service/datashare"

	"go.uber.org/zap"
)

// ApplyPending 若存在待替换的升级包则完成替换（幂等，可安全地在每次启动时调用）。
//
//	返回 true 表示本次启动发生了替换（日志中会给出提示）。
func ApplyPending() bool {
	_, applied := applyPending()
	return applied
}

// ApplyPendingAndRestart 启动编排调用：存在待替换升级包时完成落盘替换并原地
// 加载新程序映像（同 PID 自重启，systemd 无感知，服务管理器不需要任何适配）。
//
//	返回 true 表示已成功发起重启（exec 成功则本函数不再返回）；
//	返回 false 表示无升级包、替换失败或 exec 失败 —— 调用方按当前（旧）版本
//	继续启动：磁盘上已是新版本，下次重启自然生效；替换失败时升级包保留待人工处理。
func ApplyPendingAndRestart() bool {
	target, applied := applyPending()
	if !applied {
		return false
	}
	// 升级完成即上报一次（升级次数当天可见）：启动应用升级包与面板内重启
	// 是两条等价的升级路径，都必须在 exec 前同步上报（见 boot.go 说明）。
	datashare.ReportUpgrade()
	// exec 新映像前派生升级看门狗（systemctl restart 触发的启动升级同样受保护，
	// 见 watchdog.go）
	SpawnUpgradeWatchdog()
	// 升级记录：待替换包已被落盘替换，本次重启后生效
	UpgradeSvc.recordApply()
	if err := execBinary(target); err != nil {
		// exec 失败（如新程序无法执行）：不中断启动，旧版本进程继续服务
		logger.UpgradeError(`升级包已替换但重新加载程序失败，本次仍运行旧版本（下次重启生效）`, zap.Error(err))
		return false
	}
	return true
}

// applyPending 落盘替换（内部）：返回替换目标路径与是否发生替换。
// 目标路径在改名前取自启动时缓存的安装路径（ExecutablePath）——
// 替换是 rename，事后 /proc/self/exe 会跟随旧 inode 指向备份文件，不可再解析。
func applyPending() (string, bool) {
	target := ExecutablePath()
	if strings.Compare(target, ``) == 0 {
		return ``, false
	}
	pending := pendingFilePath()
	if !isUpgradePackage(pending) {
		return ``, false
	}
	UpgradeSvc.setProgress(upgradedata.Progress{Status: statusReplacing, Message: `正在替换程序文件…`})
	if err := replaceBinary(target, pending); err != nil {
		logger.UpgradeError(`应用升级包失败`, zap.Error(err))
		UpgradeSvc.setProgress(upgradedata.Progress{Status: statusError, Message: `应用升级包失败：` + err.Error()})
		// 保留升级包，便于人工替换
		return target, false
	}
	// 新旧版本标识：替换发生在旧进程内，新版本的 commit / 构建时间要重启后
	// 才注入（见「升级检查已就绪」日志）；这里记录升级前的构建标识与升级包
	// 体积，配合重启后的就绪日志即可还原「从哪升到哪」的完整链路。
	cfg := UpgradeSvc.Config()
	logger.UpgradeInfo(`程序已升级到新版本，重启后生效`,
		zap.String(`old_commit`, cfg.BuildCommit),
		zap.String(`old_build_date`, cfg.BuildDate),
		zap.String(`target`, target),
		zap.String(`backup`, target+backupSuffix))
	UpgradeSvc.setProgress(upgradedata.Progress{Status: statusDone, Message: `升级完成，当前已运行新版本`})
	return target, true
}

// isUpgradePackage 判断待替换文件是否存在且通过基础校验
func isUpgradePackage(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if err := verifyDownloaded(path, info.Size()); err != nil {
		logger.UpgradeWarn(`待替换升级包校验未通过，已忽略`,
			zap.String(`path`, path), zap.Error(err))
		_ = os.Remove(path)
		return false
	}
	return true
}

// replaceBinary 用 newBinary 覆盖 target：
// 先把旧程序改名为 .bak（保留回滚能力），再用 rename 把升级包移到目标位置
// （同一文件系统内 rename 为原子操作，避免出现半个文件）。
func replaceBinary(target, newBinary string) error {
	backup := target + backupSuffix
	if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`清理旧备份失败: %w`, err)
	}
	if err := os.Rename(target, backup); err != nil {
		return fmt.Errorf(`备份当前程序失败: %w`, err)
	}
	if err := os.Rename(newBinary, target); err != nil {
		// 回滚：把原程序挪回原位，避免升级失败导致程序消失
		if rollbackErr := os.Rename(backup, target); rollbackErr != nil {
			return fmt.Errorf(`替换程序失败: %w（回滚亦失败: %v）`, err, rollbackErr)
		}
		return fmt.Errorf(`替换程序失败: %w`, err)
	}
	// #nosec G302 -- target 是面板自身的可执行文件，必须保留可执行位
	return os.Chmod(target, 0o755)
}

// sha256File 计算文件 SHA256（日志与结果展示用，失败返回空串）
func sha256File(path string) string {
	// #nosec G304 -- 校验对象为安装目录内的升级包 / 可执行文件自身
	file, err := os.Open(path)
	if err != nil {
		return ``
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ``
	}
	return hex.EncodeToString(hash.Sum(nil))
}
