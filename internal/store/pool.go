// pool.go 连接池配置（环境变量驱动，未设置时使用内置默认值）。
package store

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
)

// 内置默认值（与 README「后端镜像运行时环境变量」表一致）
const (
	defaultMaxIdle         = 10
	defaultMaxOpen         = 100
	defaultConnMaxLifetime = time.Hour
)

// applyPool 按环境变量设置连接池参数；对应环境变量为空时使用默认值。
func applyPool(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("获取底层连接失败: %w", err)
	}
	// 变量名取自 config.PoolEnvKeys：GOPANEL_DB_MAX_IDLE 与裸名 DB_MAX_IDLE 均可生效
	sqlDB.SetMaxIdleConns(envInt(config.PoolEnvKeys.MaxIdle, defaultMaxIdle))
	sqlDB.SetMaxOpenConns(envInt(config.PoolEnvKeys.MaxOpen, defaultMaxOpen))
	sqlDB.SetConnMaxLifetime(defaultConnMaxLifetime)
	return nil
}
