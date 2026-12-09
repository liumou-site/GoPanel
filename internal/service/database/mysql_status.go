// mysql_status.go MySQL/MariaDB 服务：运行状态、参数、字符集与远程访问。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// LoadMysqlStatus 加载运行状态。
func (s *Service) LoadMysqlStatus(instanceUuid string) (*database.MysqlStatus, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	status, err := executor.LoadStatus()
	if err != nil {
		return nil, err
	}
	return &database.MysqlStatus{
		Uptime:            status[`Uptime`],
		ThreadsConnected:  status[`Threads_connected`],
		MaxUsedConns:      status[`Max_used_connections`],
		Questions:         status[`Questions`],
		BytesReceived:     status[`Bytes_received`],
		BytesSent:         status[`Bytes_sent`],
		SlowQueries:       status[`Slow_queries`],
		InnodbBufferReads: status[`Innodb_buffer_pool_reads`],
		InnodbBufferHits:  status[`Innodb_buffer_pool_read_requests`],
	}, nil
}

// LoadMysqlVariables 加载运行参数。
func (s *Service) LoadMysqlVariables(instanceUuid string) (*database.MysqlVariables, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	vars, err := executor.LoadVariables()
	if err != nil {
		return nil, err
	}
	return &database.MysqlVariables{
		MaxConnections:   vars[`max_connections`],
		InnodbBufferPool: vars[`innodb_buffer_pool_size`],
		SlowQueryLog:     vars[`slow_query_log`],
		LongQueryTime:    vars[`long_query_time`],
		WaitTimeout:      vars[`wait_timeout`],
		SortBufferSize:   vars[`sort_buffer_size`],
		JoinBufferSize:   vars[`join_buffer_size`],
		ReadBufferSize:   vars[`read_buffer_size`],
		ThreadCacheSize:  vars[`thread_cache_size`],
		TmpTableSize:     vars[`tmp_table_size`],
		KeyBufferSize:    vars[`key_buffer_size`],
	}, nil
}

// UpdateMysqlVariables 更新运行参数。
func (s *Service) UpdateMysqlVariables(req *database.MysqlVariablesUpdate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	items := make([]MysqlVariableItem, 0, len(req.Variables))
	for _, v := range req.Variables {
		items = append(items, MysqlVariableItem{Param: v.Param, Value: v.Value})
	}
	return executor.UpdateVariables(items)
}

// LoadMysqlFormatOptions 加载字符集/排序规则选项。
func (s *Service) LoadMysqlFormatOptions(instanceUuid string) ([]FormatCollationOption, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	return executor.LoadFormatCollation()
}

// LoadMysqlRemoteAccess 查询 root 远程访问状态。
func (s *Service) LoadMysqlRemoteAccess(instanceUuid string) (bool, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return false, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return false, err
	}
	users, err := executor.ListUsers()
	if err != nil {
		return false, err
	}
	for _, u := range users {
		if strings.Compare(u.Username, `root`) == 0 && strings.Compare(u.Host, `%`) == 0 {
			return true, nil
		}
	}
	return false, nil
}
