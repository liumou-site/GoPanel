// sqlite_journal.go SQLite 日志模式初始化（WAL）。
//
// 为什么必须显式开 WAL：默认的 rollback journal 模式下读会阻塞写、写会阻塞读，
// 面板的后台巡检（上游健康 / 节点监控 / 审计日志）与页面请求并发时会出现
// 「database is locked」等待（busy_timeout 5s 全部耗尽才报错）。
// WAL 让读写互不阻塞，是单机部署最直接的并发性能修复。
//
// 不在 DSN 里写 `_pragma=journal_mode(WAL)`：该 pragma 会尝试获取排他锁，
// 每条新连接都执行一次会与运行中的事务相撞（见 sqlite_dsn.go 注释），
// 因此只在连接池建立后、服务开始处理请求之前执行一次。
package store

import (
	"strings"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// ensureSQLiteJournal 对文件型 SQLite 启用 WAL；其它数据库 / 内存库直接跳过。
//
// 失败只告警不阻断启动：WAL 是性能优化，不是正确性前提（部分只读文件系统
// 或网络文件系统不允许切换日志模式）。
func ensureSQLiteJournal(db *gorm.DB, cfg config.DB) {
	driver, err := config.NormalizeDBType(cfg.Type)
	if err != nil || strings.Compare(driver, config.DriverSQLite) != 0 {
		return
	}
	if isMemorySQLite(cfg.Database) {
		return
	}
	var mode string
	if err := db.Raw(`PRAGMA journal_mode=WAL`).Scan(&mode).Error; err != nil {
		logger.Warn(`SQLite 启用 WAL 失败，继续使用默认日志模式`, zap.Error(err))
		return
	}
	if !strings.EqualFold(strings.TrimSpace(mode), `wal`) {
		logger.Warn(`SQLite 未切换到 WAL 模式`, zap.String(`journal_mode`, mode))
	}
}

// isMemorySQLite 判断 DSN 是否为内存库（内存库不支持 WAL，且无需持久化）。
func isMemorySQLite(dsn string) bool {
	lower := strings.ToLower(dsn)
	return strings.Contains(lower, `:memory:`) || strings.Contains(lower, `mode=memory`)
}
