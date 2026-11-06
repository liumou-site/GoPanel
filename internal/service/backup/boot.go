// boot.go 备份中心启动初始化：中断恢复、目录准备、内置账号与调度器。
package backup

import (
	"os"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"

	"go.uber.org/zap"
)

// Boot 面板启动时的备份中心初始化（幂等，失败仅留痕不阻断启动）：
//  1. 面板中断的 waiting / running 记录置为 failed；
//  2. 清零计划的 running 标记；
//  3. 准备备份目录骨架；
//  4. 初始化内置本地账号（不存在时创建）；
//  5. 启动定时调度器。
func (s *Service) Boot() {
	if err := s.records.MarkRunningFailed(`面板重启中断`); err != nil {
		logger.Warn(`备份记录中断恢复失败`, zap.Error(err))
	}
	if err := s.plans.ClearRunning(); err != nil {
		logger.Warn(`备份计划运行标记清理失败`, zap.Error(err))
	}
	for _, dir := range []string{
		backupRoot(),
		backupTmpDir(),
		backupDownloadDir(),
		filepathTarget(backupdata.TargetApp),
		filepathTarget(backupdata.TargetDatabase),
		filepathTarget(backupdata.TargetDirectory),
	} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			logger.Warn(`备份目录创建失败`, zap.String(`dir`, dir), zap.Error(err))
		}
	}
	if err := s.EnsureLocal(); err != nil {
		logger.Warn(`内置本地备份账号初始化失败`, zap.Error(err))
	}
	GlobalScheduler.Start()
}

// filepathTarget 目标类型的默认备份目录。
func filepathTarget(targetType string) string {
	return osPathJoin(backupRoot(), targetType)
}

// osPathJoin filepath.Join 短别名（避免 boot.go 直接依赖 path 包名混淆）。
func osPathJoin(parts ...string) string {
	return joinPath(parts...)
}
