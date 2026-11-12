// monitor_mongo.go MongoDB 实例监控采集。
package database

import (
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// monitorMongodbInstance 采集 MongoDB 指标（serverStatus）。
func monitorMongodbInstance(item *database.Database) ([]database.MonitorGroup, error) {
	executor, err := mongoExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	status, err := executor.ServerStatus()
	if err != nil {
		return nil, err
	}
	// 库数量是次要指标，读取失败不影响其余指标展示。
	dbCount := ``
	if dbs, derr := executor.ListDatabases(); derr == nil {
		dbCount = withThousands(int64(len(dbs)))
	}

	return []database.MonitorGroup{
		group(`概览`,
			metric(`version`, `版本`, status[`version`], ``),
			metric(`uptime`, `运行时长`, humanDuration(status[`uptime`]), ``),
			metric(`connections`, `当前连接`, humanCount(status[`connections.current`]), ``),
			metric(`available_connections`, `可用连接`, humanCount(status[`connections.available`]), ``),
			metric(`total_connections`, `历史连接总数`, humanCount(status[`connections.totalCreated`]), ``),
			metric(`resident_memory`, `常驻内存`, humanCount(status[`mem.resident`]), `MB`),
			metric(`virtual_memory`, `虚拟内存`, humanCount(status[`mem.virtual`]), `MB`),
		),
		group(`操作计数`,
			metric(`op_query`, `查询`, humanCount(status[`opcounters.query`]), ``),
			metric(`op_insert`, `插入`, humanCount(status[`opcounters.insert`]), ``),
			metric(`op_update`, `更新`, humanCount(status[`opcounters.update`]), ``),
			metric(`op_delete`, `删除`, humanCount(status[`opcounters.delete`]), ``),
			metric(`op_command`, `命令`, humanCount(status[`opcounters.command`]), ``),
			metric(`op_getmore`, `批量读取`, humanCount(status[`opcounters.getmore`]), ``),
		),
		group(`网络与存储`,
			metric(`net_input`, `网络入`, humanBytes(status[`network.bytesIn`]), ``),
			metric(`net_output`, `网络出`, humanBytes(status[`network.bytesOut`]), ``),
			metric(`database_count`, `业务库数量`, dbCount, ``),
		),
	}, nil
}
