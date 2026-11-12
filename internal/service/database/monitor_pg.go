// monitor_pg.go PostgreSQL 实例监控采集。
package database

import (
	"fmt"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// pgMonitorSQL PostgreSQL 监控查询：一行返回全部概览指标，避免多次往返。
//
// 计数类指标取自实例级视图（pg_stat_activity / pg_database），事务与缓存类
// 指标取自当前连接库的 pg_stat_database 行；均不需要超级用户权限。
const pgMonitorSQL = `SELECT
  split_part(current_setting('server_version'), ' ', 1),
  (SELECT count(*) FROM pg_stat_activity),
  current_setting('max_connections'),
  (SELECT count(*) FROM pg_stat_activity WHERE state = 'active'),
  (SELECT count(*) FROM pg_stat_activity WHERE state = 'idle'),
  (SELECT count(*) FROM pg_database WHERE NOT datistemplate),
  pg_database_size(current_database()),
  extract(epoch FROM (now() - pg_postmaster_start_time()))::bigint,
  xact_commit, xact_rollback, blks_read, blks_hit, temp_files, deadlocks,
  tup_fetched, tup_returned
FROM pg_stat_database
WHERE datname = current_database()`

// monitorPostgresqlInstance 采集 PostgreSQL 指标。
func monitorPostgresqlInstance(item *database.Database) ([]database.MonitorGroup, error) {
	executor, err := pgExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	rows, err := executor.QueryRows(pgMonitorSQL)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(rows[0]) < 16 {
		return nil, fmt.Errorf(`PostgreSQL 未返回监控数据`)
	}
	row := rows[0]
	connections := parseNum(row[1])
	maxConnections := parseNum(row[2])
	commits, rollbacks := parseNum(row[8]), parseNum(row[9])
	blksRead, blksHit := parseNum(row[10]), parseNum(row[11])
	uptime := parseNum(row[7])
	tps := 0.0
	if uptime > 0 {
		tps = (commits + rollbacks) / uptime
	}

	return []database.MonitorGroup{
		group(`概览`,
			metric(`version`, `版本`, row[0], ``),
			metric(`uptime`, `运行时长`, humanDuration(row[7]), ``),
			metric(`connections`, `当前连接`, humanCount(row[1]), ``),
			metric(`active_connections`, `活跃连接`, humanCount(row[3]), ``),
			metric(`idle_connections`, `空闲连接`, humanCount(row[4]), ``),
			metric(`max_connections`, `最大连接`, humanCount(row[2]), ``),
			metric(`connection_usage`, `连接使用率`, percent(connections, maxConnections), `%`),
		),
		group(`事务与缓存`,
			metric(`xact_commit`, `提交事务`, humanCount(row[8]), ``),
			metric(`xact_rollback`, `回滚事务`, humanCount(row[9]), ``),
			metric(`tps`, `平均 TPS`, formatFloat(tps, 2), ``),
			metric(`cache_hit_rate`, `缓存命中率`, percent(blksHit, blksHit+blksRead), `%`),
			metric(`blks_hit`, `缓存块读`, humanCount(row[11]), ``),
			metric(`blks_read`, `磁盘块读`, humanCount(row[10]), ``),
			metric(`deadlocks`, `死锁`, humanCount(row[13]), ``),
			metric(`temp_files`, `临时文件`, humanCount(row[12]), ``),
		),
		group(`数据规模`,
			metric(`database_count`, `业务库数量`, humanCount(row[5]), ``),
			metric(`database_size`, `当前库大小`, humanBytes(row[6]), ``),
			metric(`tup_fetched`, `索引扫描行数`, humanCount(row[14]), ``),
			metric(`tup_returned`, `全表扫描行数`, humanCount(row[15]), ``),
		),
	}, nil
}
