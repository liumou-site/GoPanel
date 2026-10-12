// stats.go 守护统计：监控周期数 / 成功恢复次数 / 最近检查与恢复时间。
//
// 统计随监控循环累计，并持久化到面板 KV（与开关同属 sshguard 类型），
// 面板重启后依旧延续；读取与落盘均在短锁内完成，接口低频调用无压力。
package sshguard

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/kv"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
)

// 统计指标 KV 键（childKeyType 一律 string）
const (
	kvStatCheck     = `check_count`   // 累计监控周期数
	kvStatRecover   = `recover_count` // 累计成功恢复次数
	kvStatLastCheck = `last_check`    // 最近检查时间（Unix 秒）
	kvStatLastRec   = `last_recover`  // 最近成功恢复时间（Unix 秒）
)

// 守护统计内存态（写入 KV 前先落内存，读取不触库）
var (
	statMu        sync.Mutex
	statChecks    int64     // 累计监控周期数
	statRecovers  int64     // 累计成功恢复次数
	statLastCheck time.Time // 最近检查时间
	statLastRec   time.Time // 最近成功恢复时间
)

// statLoad 从 KV 载入历史统计（监控循环启动 / 恢复时调用，保证重启后延续）。
func statLoad() {
	statMu.Lock()
	defer statMu.Unlock()
	statChecks = statKVInt(kvStatCheck)
	statRecovers = statKVInt(kvStatRecover)
	if ts := statKVInt(kvStatLastCheck); ts > 0 {
		statLastCheck = time.Unix(ts, 0)
	}
	if ts := statKVInt(kvStatLastRec); ts > 0 {
		statLastRec = time.Unix(ts, 0)
	}
}

// statSnapshot 返回统计快照（供状态接口装配；时间为空串表示尚无记录）。
func statSnapshot() (checks, recovers int64, lastCheck, lastRec string) {
	statMu.Lock()
	defer statMu.Unlock()
	checks, recovers = statChecks, statRecovers
	if !statLastCheck.IsZero() {
		lastCheck = statLastCheck.Format(`2006-01-02 15:04:05`)
	}
	if !statLastRec.IsZero() {
		lastRec = statLastRec.Format(`2006-01-02 15:04:05`)
	}
	return
}

// statRecordCheck 记录一次监控周期结束（每次 RunOnce 返回后调用）。
func statRecordCheck() {
	statMu.Lock()
	defer statMu.Unlock()
	now := time.Now()
	statChecks++
	statLastCheck = now
	persistStat(kvStatCheck, statChecks)
	persistStat(kvStatLastCheck, now.Unix())
}

// statRecordRecover 记录一次守护成功恢复（检出异常后本周期恢复正常）。
func statRecordRecover() {
	statMu.Lock()
	defer statMu.Unlock()
	now := time.Now()
	statRecovers++
	statLastRec = now
	persistStat(kvStatRecover, statRecovers)
	persistStat(kvStatLastRec, now.Unix())
}

// statKVInt 读取 KV 中的整数统计（缺失 / 非法返回 0）。
func statKVInt(key string) int64 {
	v, ok, err := kv.New().GetValue(kvType, key)
	if err != nil {
		logger.Warn(`读取 SSH 守护统计失败`, zap.String(`key`, key), zap.Error(err))
		return 0
	}
	if !ok {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// persistStat 低频写回统计到 KV（失败仅告警，不阻塞监控循环）。
func persistStat(key string, v int64) {
	if err := kv.New().SetValue(kvType, key, strconv.FormatInt(v, 10), `string`); err != nil {
		logger.Warn(`保存 SSH 守护统计失败`, zap.String(`key`, key), zap.Error(err))
	}
}
