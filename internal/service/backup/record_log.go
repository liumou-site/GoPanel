// record_log.go 记录删除的 best-effort 日志留痕。
package backup

import (
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// loggerRecordDelete 远端对象删除失败的留痕（不阻断记录删除）。
func loggerRecordDelete(recordId uint, account string, err error) {
	logger.Warn(`备份对象删除失败（账号）`,
		zap.Uint(`record_id`, recordId),
		zap.String(`account`, account),
		zap.Error(err),
	)
}
