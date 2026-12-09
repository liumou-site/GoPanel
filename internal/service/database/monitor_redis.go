// monitor_redis.go Redis/Valkey 实例监控采集。
package database

import (
	"strconv"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// monitorRedisInstance 采集 Redis/Valkey 指标（INFO 输出，本地容器由 redis-cli 取同一份）。
func monitorRedisInstance(item *database.Database) ([]database.MonitorGroup, error) {
	executor, err := redisExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	info, err := executor.Status()
	if err != nil {
		return nil, err
	}
	hits, misses := parseNum(info[`keyspace_hits`]), parseNum(info[`keyspace_misses`])
	version := info[`valkey_version`]
	if strings.Compare(version, ``) == 0 {
		version = info[`redis_version`]
	}
	if strings.Compare(version, ``) == 0 {
		version = item.Version
	}
	maxMemory := info[`maxmemory_human`]
	if strings.Compare(maxMemory, ``) == 0 || strings.Compare(maxMemory, `0`) == 0 || strings.Compare(maxMemory, `0B`) == 0 {
		maxMemory = `不限制`
	}

	return []database.MonitorGroup{
		group(`概览`,
			metric(`version`, `版本`, version, ``),
			metric(`uptime`, `运行时长`, humanDuration(info[`uptime_in_seconds`]), ``),
			metric(`connections`, `客户端连接`, humanCount(info[`connected_clients`]), ``),
			metric(`blocked_clients`, `阻塞客户端`, humanCount(info[`blocked_clients`]), ``),
			metric(`used_memory`, `内存占用`, info[`used_memory_human`], ``),
			metric(`peak_memory`, `内存峰值`, info[`used_memory_peak_human`], ``),
			metric(`max_memory`, `最大内存`, maxMemory, ``),
		),
		group(`缓存效率`,
			metric(`keyspace_hit_rate`, `命中率`, percent(hits, hits+misses), `%`),
			metric(`keyspace_hits`, `命中次数`, humanCount(info[`keyspace_hits`]), ``),
			metric(`keyspace_misses`, `未命中次数`, humanCount(info[`keyspace_misses`]), ``),
			metric(`keys`, `键总数`, redisKeyspaceKeys(info), ``),
			metric(`expired_keys`, `过期键`, humanCount(info[`expired_keys`]), ``),
			metric(`evicted_keys`, `驱逐键`, humanCount(info[`evicted_keys`]), ``),
		),
		group(`吞吐与网络`,
			metric(`ops_per_sec`, `每秒操作`, humanCount(info[`instantaneous_ops_per_sec`]), ``),
			metric(`total_commands`, `累计命令`, humanCount(info[`total_commands_processed`]), ``),
			metric(`total_connections`, `累计连接`, humanCount(info[`total_connections_received`]), ``),
			metric(`net_input`, `网络入`, humanBytes(info[`total_net_input_bytes`]), ``),
			metric(`net_output`, `网络出`, humanBytes(info[`total_net_output_bytes`]), ``),
		),
		group(`持久化`,
			metric(`rdb_status`, `RDB 状态`, info[`rdb_last_bgsave_status`], ``),
			metric(`aof_enabled`, `AOF`, redisAofState(info[`aof_enabled`]), ``),
			metric(`rdb_last_save`, `上次保存`, humanAgo(info[`rdb_last_save_time`]), ``),
		),
	}, nil
}

// redisKeyspaceKeys 汇总 INFO 中 dbN 分段的 keys 数。
func redisKeyspaceKeys(info map[string]string) string {
	var total int64
	for key, value := range info {
		if !strings.HasPrefix(key, `db`) || !allDigits(strings.TrimPrefix(key, `db`)) {
			continue
		}
		for _, part := range strings.Split(value, `,`) {
			if !strings.HasPrefix(part, `keys=`) {
				continue
			}
			n, err := strconv.ParseInt(strings.TrimPrefix(part, `keys=`), 10, 64)
			if err == nil {
				total += n
			}
		}
	}
	return withThousands(total)
}

// redisAofState 把 Redis 的 aof_enabled 0/1 转成可读状态。
func redisAofState(v string) string {
	switch strings.TrimSpace(v) {
	case `1`:
		return `已开启`
	case `0`:
		return `未开启`
	default:
		return v
	}
}

// allDigits 判断字符串是否全为数字（空串返回 false）。
func allDigits(v string) bool {
	if strings.Compare(v, ``) == 0 {
		return false
	}
	for _, ch := range v {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
