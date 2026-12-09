// monitor_mysql.go MySQL/MariaDB 实例监控采集。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// monitorMysqlInstance 采集 MySQL/MariaDB 指标。
//
// 指标来自 SHOW GLOBAL STATUS / SHOW GLOBAL VARIABLES；本地容器实例由执行器在
// 容器内跑同一组命令（见 mysql.go queryContainer），与远程实例同口径。
func monitorMysqlInstance(item *database.Database) ([]database.MonitorGroup, error) {
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	status, err := executor.LoadStatus()
	if err != nil {
		return nil, err
	}
	vars, err := executor.LoadVariables()
	if err != nil {
		return nil, err
	}
	st, vr := lowerKeyMap(status), lowerKeyMap(vars)

	uptime := parseNum(st[`uptime`])
	questions := parseNum(st[`questions`])
	connections := parseNum(st[`threads_connected`])
	maxConnections := parseNum(vr[`max_connections`])
	reads := parseNum(st[`innodb_buffer_pool_reads`])
	readRequests := parseNum(st[`innodb_buffer_pool_read_requests`])
	qps := 0.0
	if uptime > 0 {
		qps = questions / uptime
	}
	version := vr[`version`]
	if strings.Compare(version, ``) == 0 {
		version = item.Version
	}

	return []database.MonitorGroup{
		group(`概览`,
			metric(`version`, `版本`, version, ``),
			metric(`uptime`, `运行时长`, humanDuration(st[`uptime`]), ``),
			metric(`connections`, `当前连接`, humanCount(st[`threads_connected`]), ``),
			metric(`running_threads`, `活跃线程`, humanCount(st[`threads_running`]), ``),
			metric(`max_connections`, `最大连接`, humanCount(vr[`max_connections`]), ``),
			metric(`connection_usage`, `连接使用率`, percent(connections, maxConnections), `%`),
		),
		group(`吞吐与流量`,
			metric(`questions`, `累计查询`, humanCount(st[`questions`]), ``),
			metric(`qps`, `平均 QPS`, formatFloat(qps, 2), ``),
			metric(`slow_queries`, `慢查询`, humanCount(st[`slow_queries`]), ``),
			metric(`bytes_received`, `接收流量`, humanBytes(st[`bytes_received`]), ``),
			metric(`bytes_sent`, `发送流量`, humanBytes(st[`bytes_sent`]), ``),
			metric(`max_used_connections`, `历史连接峰值`, humanCount(st[`max_used_connections`]), ``),
		),
		group(`InnoDB 缓存`,
			metric(`buffer_hit_rate`, `缓冲池命中率`, percent(readRequests-reads, readRequests), `%`),
			metric(`buffer_read_requests`, `逻辑读取`, humanCount(st[`innodb_buffer_pool_read_requests`]), ``),
			metric(`buffer_reads`, `物理读取`, humanCount(st[`innodb_buffer_pool_reads`]), ``),
			metric(`buffer_pool_size`, `缓冲池大小`, humanBytes(vr[`innodb_buffer_pool_size`]), ``),
			metric(`buffer_dirty_pages`, `脏页数`, humanCount(st[`innodb_buffer_pool_pages_dirty`]), ``),
			metric(`row_lock_waits`, `行锁等待`, humanCount(st[`innodb_row_lock_waits`]), ``),
		),
	}, nil
}
