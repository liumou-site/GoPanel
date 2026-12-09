// pool.go 连接池配置（环境变量驱动，未设置时使用内置默认值）。
package store

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// 内置默认值（与 README「后端镜像运行时环境变量」表一致）
const (
	defaultMaxIdle         = 10
	defaultMaxOpen         = 100
	defaultConnMaxLifetime = time.Hour
	// defaultSQLiteMaxOpen SQLite 是单文件单写者：连接开太多只会在写锁上
	// 排队（每个连接最多等 busy_timeout），反而拉高尾延迟。10 条足够覆盖
	// 读并发，写由 _txlock=immediate 串行。
	defaultSQLiteMaxOpen = 10
)

// applyPool 按环境变量设置连接池参数；对应环境变量为空时使用默认值。
// cfg 用于按驱动给不同默认值（SQLite 与网络数据库的合理连接数不同）。
func applyPool(db *gorm.DB, cfg config.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("获取底层连接失败: %w", err)
	}
	maxOpen := defaultMaxOpen
	if driver, derr := config.NormalizeDBType(cfg.Type); derr == nil && strings.Compare(driver, config.DriverSQLite) == 0 {
		maxOpen = defaultSQLiteMaxOpen
	}
	// 变量名取自 config.PoolEnvKeys：GOPANEL_DB_MAX_IDLE 与裸名 DB_MAX_IDLE 均可生效
	sqlDB.SetMaxIdleConns(envInt(config.PoolEnvKeys.MaxIdle, defaultMaxIdle))
	sqlDB.SetMaxOpenConns(envInt(config.PoolEnvKeys.MaxOpen, maxOpen))
	sqlDB.SetConnMaxLifetime(defaultConnMaxLifetime)
	return nil
}
