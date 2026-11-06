// helpers.go 备份中心通用小工具：大小格式化 / 上传超时 / 记录失败回写。
package backup

import (
	"fmt"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"

	"go.uber.org/zap"
)

// uploadTimeout 单账号上传 / 下载超时。
const uploadTimeout = 30 * time.Minute

// humanSize 字节数人性化展示（MB 起步向下取整到 1 位小数）。
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf(`%d B`, n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(`%.1f %cB`, float64(n)/float64(div), `KMGTPE`[exp])
}

// failRecord 记录置为失败（含日志；记录自身更新失败仅留痕）。
func (s *Service) failRecord(rec *backupdata.BackupRecord, cause error) {
	rec.Status = backupdata.StatusFailed
	rec.Message = cause.Error()
	if err := s.records.Update(rec); err != nil {
		logger.Warn(`备份记录失败状态回写失败`,
			zap.Uint(`record_id`, rec.Id),
			zap.Error(err),
		)
	}
}
