// rollback.go 版本回滚：把当前程序与 GoPanel.bak 互换后原地重启。
//
// 升级流程（apply.go replaceBinary）会把旧程序保留为 GoPanel.bak，
// 本文件在其上提供 1Panel 风格的「回滚到上一版本」：
//   - 备份与当前程序互换（swap，可再次执行切回新版本，备份始终保留）；
//   - 移除待替换的新版本升级包（避免重启后被 ApplyPending 覆盖回滚结果）；
//   - 原地重启（syscall.Exec 自重启，与 RestartProcess 一致）。
package upgrade

import (
	"errors"
	"fmt"
	"os"
	"strings"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// errNoBackup 备份不存在或校验未通过
var errNoBackup = errors.New(`回滚备份不存在或校验未通过`)

// RollbackStatus 返回回滚可用性信息
func (s *Service) RollbackStatus() upgradedata.RollbackStatus {
	s.init()
	st := upgradedata.RollbackStatus{Available: s.Restartable(), BackupPath: s.backupPath()}
	if strings.Compare(st.BackupPath, ``) != 0 {
		if info, err := os.Stat(st.BackupPath); err == nil && !info.IsDir() {
			st.HasBackup = true
			st.BackupSize = info.Size()
			st.BackupModTime = info.ModTime().Unix()
		}
	}
	return st
}

// Rollback 把当前程序与备份互换，移除待替换升级包并原地重启。
// 备份互换意味着可再次执行 Rollback 切回新版本。
func (s *Service) Rollback() error {
	if !s.Restartable() {
		return errRestartUnsupported
	}
	if err := rollbackSwap(); err != nil {
		return err
	}
	// 升级记录：手动回滚（互换后 exec 的是旧版本；看门狗回滚走标记补写，不在此记录）
	s.record(upgradedata.RecordParams{
		Action:  upgradedata.RecordActionRollback,
		Source:  upgradedata.RecordSourceManual,
		Success: true,
		Message: `已回滚到备份版本`,
	})
	logger.UpgradeInfo(`程序已回滚到备份版本，即将重启`, zap.String(`target`, ExecutablePath()))
	s.setProgress(upgradedata.Progress{Status: statusReplacing, Message: `正在回滚到上一版本并重启…`})
	return nil
}

// rollbackSwap 落盘回滚互换：校验备份 → 互换 → 清理待替换升级包。
// Rollback（面板内）与 RollbackBinarySwap（看门狗等外部进程）共用。
// 看门狗子进程的 ExecutablePath() 是它自己被 exec 的路径（GoPanel.bak），
// 必须改用父进程注入的安装路径（见 watchdog.go envWatchExe）。
func rollbackSwap() error {
	target := installPathOverride
	if strings.Compare(strings.TrimSpace(target), ``) == 0 {
		target = ExecutablePath()
	}
	if strings.Compare(target, ``) == 0 {
		return errors.New(`无法确定程序路径，回滚失败`)
	}
	backup := target + backupSuffix
	info, err := os.Stat(backup)
	if err != nil || info.IsDir() {
		return errNoBackup
	}
	if err := verifyDownloaded(backup, info.Size()); err != nil {
		return fmt.Errorf(`%w: %v`, errNoBackup, err)
	}
	if err := swapBinary(target, backup); err != nil {
		return err
	}
	// 回滚后不再应用之前下载的新版本升级包
	if err := os.Remove(pendingFilePath()); err != nil && !os.IsNotExist(err) {
		logger.UpgradeWarn(`清理待替换升级包失败`, zap.String(`path`, pendingFilePath()), zap.Error(err))
	}
	return nil
}

// RollbackBinarySwap 外部进程的回滚互换入口（升级看门狗用）：校验备份 →
// 互换 → 清理待替换升级包；不触碰进度状态、不重启——重启方式由调用方决定
// （看门狗走 systemctl restart，面板内走 syscall.Exec）。
func RollbackBinarySwap() error {
	return rollbackSwap()
}

// swapBinary 原子交换当前程序与备份（三步 rename；中途失败会尽力恢复原状）
func swapBinary(target, backup string) error {
	tmp := target + `.rollback-tmp`
	_ = os.Remove(tmp)
	if err := os.Rename(target, tmp); err != nil {
		return fmt.Errorf(`移出当前程序失败: %w`, err)
	}
	if err := os.Rename(backup, target); err != nil {
		_ = os.Rename(tmp, target) // 尽力恢复
		return fmt.Errorf(`备份程序换入失败: %w`, err)
	}
	if err := os.Rename(tmp, backup); err != nil {
		return fmt.Errorf(`当前程序归档失败: %w`, err)
	}
	return nil
}

// backupPath 当前程序的备份路径（无法确定程序路径时为空）
func (s *Service) backupPath() string {
	exe := ExecutablePath()
	if strings.Compare(exe, ``) == 0 || strings.Compare(strings.TrimSpace(exe), `/`) == 0 {
		return ``
	}
	return exe + backupSuffix
}
