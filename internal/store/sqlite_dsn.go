package store

import (
	"strconv"
	"strings"
)

// sqliteBusyTimeoutMS SQLite 写锁等待时间。
//
// 面板的审计日志、任务状态与业务读请求会并发访问同一个库文件；SQLite 默认
// busy_timeout=0，遇到写锁立即返回 SQLITE_BUSY，调用方常把它误判成业务错误
// （例如登录时把读用户失败当成「用户名或密码错误」）。这里统一给每个连接
// 设置等待窗口，让短事务排队而不是直接失败。
const sqliteBusyTimeoutMS = 5000

// sqliteDSN 为 SQLite 追加 busy_timeout 与 _txlock=immediate；调用方已显式
// 配置时不重复追加。
//
// _txlock=immediate：GORM 事务默认 BEGIN DEFERRED，先读后写时锁从 SHARED
// 升级 RESERVED，若期间别的连接已写入，SQLite 立即返回 SQLITE_BUSY 且
// busy_handler 不会被调用（经典升级死锁，TestUpstreamAPI 与异步探活并发写
// 即此形态）。事务一律以 RESERVED 开局，配合 busy_timeout 让写入排队。
//
// 不在 DSN 里逐连接设置 journal_mode：每条新连接执行
// `PRAGMA journal_mode(WAL)` 会尝试获取排他锁，和正在执行的事务相撞时反而
// 立即返回 SQLITE_BUSY。WAL 应在单连接初始化阶段设置一次，不能塞进连接串。
func sqliteDSN(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if strings.Compare(dsn, ``) == 0 || strings.Contains(dsn, `busy_timeout`) {
		return dsn
	}
	sep := `?`
	if strings.Contains(dsn, `?`) {
		sep = `&`
	}
	return dsn + sep + `_pragma=busy_timeout(` + strconv.Itoa(sqliteBusyTimeoutMS) + `)&_txlock=immediate`
}
