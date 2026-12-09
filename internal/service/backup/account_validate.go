// account_validate.go 备份账号入参校验与状态回写日志。
package backup

import (
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"

	"go.uber.org/zap"
)

// validateS3 校验 S3 账号必填项。
func validateS3(endpoint, bucket, accessKey, secretKey string) error {
	if strings.Compare(endpoint, ``) == 0 || strings.Compare(bucket, ``) == 0 || strings.Compare(accessKey, ``) == 0 || strings.Compare(secretKey, ``) == 0 {
		return backupdata.ErrS3FieldsMissing
	}
	return nil
}

// loggerAccountStatus 账号状态回写失败的留痕（best-effort，不对外报错）。
func loggerAccountStatus(id uint, err error) {
	logger.Debug(`备份账号状态回写失败`,
		zap.Uint(`account_id`, id),
		zap.Error(err),
	)
}
