// Package store 统一管理 GORM 连接与数据库迁移。
//
// 替换对象：webcore 的 webx-top/db factory、databases/bridge、dbschema。
// 选型：GORM（主流、活跃）+ golang-migrate（SQL 迁移，阶段 3 接入）；
// sqlite 使用 glebarez/sqlite（纯 Go，无 cgo，跨平台可编译）。
//
// 连接参数（连接池 / 建连超时 / 失败重试）全部由环境变量驱动，
// 与文档、编排、1Panel 模板保持一致，见 pool.go / retry.go 与 internal/config/env.go。
package store

import (
	"fmt"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger2 "cnb.cool/liumou178/GoPanel/internal/log"
)

// 连接重试默认值见 retry.go（defaultRetry / defaultRetryInterval）。
// 容器编排里数据库容器往往晚于后端就绪，带重试可避免
// 「首次连接失败即退出 → 反复重启」的启动风暴，可通过
// GOPANEL_DB_RETRY / GOPANEL_DB_RETRY_INTERVAL（或 DB_RETRY / DB_RETRY_INTERVAL）调整。

// Open 按配置建立 GORM 连接（含连接池、建连超时与失败重试）。
// 连接参数取自环境变量，未设置时使用内置默认值（见 pool.go / retry.go）。
// 返回的错误包含数据库类型与脱敏后的连接目标，便于直接定位配置问题。
func Open(cfg config.DB) (*gorm.DB, error) {
	// 外部库没有库名时不能进重试循环：空 dbname 会让 PostgreSQL 驱动把
	// 连接串里的下一个参数（sslmode）当成库名，报出的却是 TLS 错误或
	// `database "sslmode=disable" does not exist`，把配置问题伪装成网络 /
	// 证书问题。这里直接拒绝，错误里点名环境变量。
	driver, err := config.NormalizeDBType(cfg.Type)
	if err != nil {
		return nil, err
	}
	if driver != config.DriverSQLite && strings.TrimSpace(cfg.Database) == "" {
		return nil, fmt.Errorf(`数据库名称为空（db.database / GOPANEL_DB_DATABASE）：外部数据库必须指定库名`)
	}
	dial, err := dialector(cfg)
	if err != nil {
		return nil, err
	}
	gcfg := &gorm.Config{}
	if cfg.Debug {
		gcfg.Logger = logger.Default.LogMode(logger.Info)
	}

	db, err := connect(cfg, dial, gcfg)
	if err != nil {
		return nil, err
	}
	// SQLite 文件库先切 WAL（读写互不阻塞），再按驱动配置连接池
	ensureSQLiteJournal(db, cfg)
	if err := applyPool(db, cfg); err != nil {
		return nil, err
	}
	if err := registerUUIDCallback(db); err != nil {
		return nil, err
	}
	return db, nil
}

// retryPolicy 读取重试次数与间隔：环境变量优先，其次默认值。
// 取值非法（非正整数 / 时长解析失败）时回退默认值，不阻断启动。
func retryPolicy() (int, time.Duration) {
	times := defaultRetry
	interval := defaultRetryInterval

	// 变量名来自 config.PoolEnvKeys（GOPANEL_ 前缀与裸名成对），
	// 由 internal/config 的部署契约测试保证与编排 / 文档一致
	if v, ok := config.FirstEnvInt(config.PoolEnvKeys.Retry...); ok {
		times = v
	}
	if v, ok := config.FirstEnvDuration(config.PoolEnvKeys.RetryInterval...); ok {
		interval = v
	}
	if times < 1 {
		times = 1
	}
	if interval <= 0 {
		interval = defaultRetryInterval
	}
	return times, interval
}

// retryHint 在最终失败时输出脱敏的连接摘要，便于定位「哪个库、哪个主机」。
func retryHint(cfg config.DB) string {
	return fmt.Sprintf("%s: %s", cfg.Type, cfg.Summary())
}

// dialector 按数据库类型返回 GORM 驱动。
// 类型归一化与合法性校验统一由 config.NormalizeDBType 负责，
// 保证「配置校验」与「驱动选择」不会出现两套类型判断。
func dialector(cfg config.DB) (gorm.Dialector, error) {
	driver, err := config.NormalizeDBType(cfg.Type)
	if err != nil {
		return nil, err
	}
	switch driver {
	case config.DriverMySQL:
		return mysql.Open(cfg.DSN()), nil
	case config.DriverPostgres:
		return postgres.Open(cfg.DSN()), nil
	case config.DriverSQLite:
		return sqlite.Open(sqliteDSN(cfg.DSN())), nil
	default:
		return nil, fmt.Errorf("不支持的数据库类型 %q", cfg.Type)
	}
}

// logRetry 输出单次重试的 warn 日志（最终失败由 connect 以 error 级输出）。
func logRetry(p logRetryParams) {
	logger2.Warn(`数据库连接失败，稍后重试`,
		zap.Int(`attempt`, p.attempt),
		zap.Int(`max_attempts`, p.max),
		zap.Duration(`interval`, p.interval),
		zap.String(`db`, retryHint(p.cfg)),
		zap.Error(p.err),
	)
}
