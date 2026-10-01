// retry.go 建连超时与失败重试（数据库暂未就绪时避免后端直接退出）。
package store

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"cnb.cool/liumou.site/GoPanel/internal/config"
)

// 内置默认值（与 README / 1Panel 模板一致）
const (
	// defaultConnectTimeout 单次建连超时
	defaultConnectTimeout = 10 * time.Second
	// defaultRetry 建连失败重试次数
	defaultRetry = 5
	// defaultRetryInterval 重试间隔
	defaultRetryInterval = 3 * time.Second
)

// logRetryParams 单次建连重试的告警日志参数。
type logRetryParams struct {
	// attempt 当前第几次重试（从 1 起）
	attempt int
	// max 总重试次数
	max int
	// interval 两次重试之间的等待时长
	interval time.Duration
	// cfg 数据库配置（用于摘要脱敏展示）
	cfg config.DB
	// err 本次建连失败的错误
	err error
}

// connect 在 connectTimeout 内建连，失败按 retry / retryInterval 重试。
// 重试只针对网络型数据库的连接错误：SQLite 等本地文件库、驱动不支持等
// 确定性错误会立即返回，避免无谓等待。
//
// 重试次数与间隔由 retryPolicy 统一读取（GOPANEL_DB_RETRY / DB_RETRY，
// GOPANEL_DB_RETRY_INTERVAL / DB_RETRY_INTERVAL），非网络型数据库（SQLite）只尝试一次。
func connect(cfg config.DB, dial gorm.Dialector, gcfg *gorm.Config) (*gorm.DB, error) {
	timeout := envDuration(config.PoolEnvKeys.ConnectTimeout, defaultConnectTimeout)
	attempts, interval := retryPolicy()
	if cfg.DefaultPort() <= 0 { // 无网络端口 ⇒ 本地文件库，不重试
		attempts = 1
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		db, err := openWithin(dial, gcfg, timeout)
		if err == nil {
			return db, nil
		}
		lastErr = err
		if !retryable(err) || attempt == attempts {
			break
		}
		// 重试只打印 warn：最终失败仍会以 error 级日志输出，避免刷屏
		logRetry(logRetryParams{attempt: attempt, max: attempts, interval: interval, cfg: cfg, err: err})
		time.Sleep(interval)
	}
	return nil, fmt.Errorf("连接数据库失败（已重试 %d 次）: %s: %w", attempts, cfg.Summary(), lastErr)
}

// openWithin 在 timeout 内完成 gorm.Open，超时后返回错误。
func openWithin(dial gorm.Dialector, gcfg *gorm.Config, timeout time.Duration) (*gorm.DB, error) {
	type result struct {
		// db 建连成功的 gorm 实例
		db *gorm.DB
		// err 建连失败的错误
		err error
	}
	done := make(chan result, 1)
	go func() {
		db, err := gorm.Open(dial, gcfg)
		done <- result{db: db, err: err}
	}()
	if timeout <= 0 {
		out := <-done
		return out.db, out.err
	}
	select {
	case out := <-done:
		return out.db, out.err
	case <-time.After(timeout):
		return nil, fmt.Errorf("连接数据库超时（%s）", timeout)
	}
}

// retryable 判断错误是否值得重试：连接类错误重试，其余（如类型不支持）立即返回。
func retryable(err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errorsIs(err, gorm.ErrInvalidDB), errorsIs(err, gorm.ErrUnsupportedDriver):
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, keyword := range []string{
		"connection refused", "actively refused", "no connection could be made",
		"no such host", "timeout", "timed out",
		"i/o timeout", "连接数据库超时", "connection reset", "broken pipe",
		"database system is starting up", "starting up",
	} {
		if strings.Contains(msg, keyword) {
			return true
		}
	}
	return false
}

// envInt 读取整型环境变量（支持多个候选名，前者优先），未设置或非法时返回默认值。
func envInt(keys []string, fallback int) int {
	value := firstEnvValue(keys)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// envDuration 读取时长环境变量（time.ParseDuration，支持多个候选名），未设置或非法时返回默认值。
func envDuration(keys []string, fallback time.Duration) time.Duration {
	value := firstEnvValue(keys)
	if value == "" {
		return fallback
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

// firstEnvValue 返回候选变量中第一个非空取值（两侧空白剔除）。
// 供 envInt / envDuration 使用：连接池与重试参数同时接受
// GOPANEL_DB_* 与不带前缀的 DB_*（见 config.PoolEnvKeys）。
func firstEnvValue(keys []string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

// firstEnvInt 返回第一个可解析为正整数的环境变量取值。
// 供 retryPolicy 使用：重试次数接受 GOPANEL_DB_RETRY / DB_RETRY 两种写法。
func firstEnvInt(keys ...string) (int, bool) {
	return config.FirstEnvInt(keys...)
}

// firstEnvDuration 返回第一个可解析为时长的环境变量取值（如 3s / 500ms）。
func firstEnvDuration(keys ...string) (time.Duration, bool) {
	for _, key := range keys {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		if d, err := time.ParseDuration(value); err == nil && d > 0 {
			return d, true
		}
	}
	return 0, false
}
