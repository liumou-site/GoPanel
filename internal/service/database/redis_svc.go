// redis_svc.go Redis 服务：配置、状态、密码、持久化。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// redisExecFrom 从实例记录构造 Redis 执行器。
func redisExecFrom(item *database.Database) (*redisExec, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return nil, err
	}
	timeout := item.Timeout
	if timeout == 0 {
		timeout = 30
	}
	if strings.EqualFold(item.From, database.FromLocal) {
		return &redisExec{container: item.Address, endpoint: item.EngineEndpoint, password: pass, timeout: timeout}, nil
	}
	cli, err := (DBInfo{
		Type: item.Type, Address: item.Address, Port: item.Port,
		Password: pass, Timeout: timeout,
	}).OpenRedis()
	if err != nil {
		return nil, err
	}
	return &redisExec{cli: cli, timeout: timeout}, nil
}

// LoadRedisConf 读取 Redis 关键配置。
func (s *Service) LoadRedisConf(instanceUuid string) (*database.RedisConfView, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return nil, err
	}
	conf, err := executor.Config(`timeout`, `maxclients`, `requirepass`, `maxmemory`)
	if err != nil {
		return nil, err
	}
	view := &database.RedisConfView{
		Name:          item.Name,
		Port:          util.ToInt64(uint(item.Port)),
		ContainerName: item.Address,
		Timeout:       conf[`timeout`],
		Maxclients:    conf[`maxclients`],
		Requirepass:   conf[`requirepass`],
		Maxmemory:     conf[`maxmemory`],
	}
	return view, nil
}

// UpdateRedisConf 更新 Redis 运行配置。
func (s *Service) UpdateRedisConf(req *database.RedisConfUpdate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return err
	}
	updates := []struct {
		key, value string // 配置项名与新值
	}{
		{`timeout`, req.Timeout},
		{`maxclients`, req.Maxclients},
		{`maxmemory`, req.Maxmemory},
	}
	for _, u := range updates {
		if strings.Compare(u.value, ``) == 0 {
			continue
		}
		if err := executor.SetConfig(u.key, u.value); err != nil {
			return err
		}
	}
	return nil
}

// LoadRedisStatus 读取 Redis 运行状态。
func (s *Service) LoadRedisStatus(instanceUuid string) (*database.RedisStatusView, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return nil, err
	}
	info, err := executor.Status()
	if err != nil {
		return nil, err
	}
	picked := PickStatus(info)
	return &database.RedisStatusView{
		TcpPort:                  picked[redisKeyTcpPort],
		UptimeInDays:             picked[redisKeyUptimeInDays],
		ConnectedClients:         picked[redisKeyConnectedClients],
		UsedMemory:               picked[redisKeyUsedMemory],
		UsedMemoryRss:            picked[redisKeyUsedMemoryRss],
		UsedMemoryPeak:           picked[redisKeyUsedMemoryPeak],
		MemFragmentationRatio:    picked[redisKeyMemFragRatio],
		TotalConnectionsReceived: picked[redisKeyTotalConns],
		TotalCommandsProcessed:   picked[redisKeyTotalCommands],
		InstantaneousOpsPerSec:   picked[redisKeyOpsPerSec],
		KeyspaceHits:             picked[redisKeyKeyspaceHits],
		KeyspaceMisses:           picked[redisKeyKeyspaceMisses],
	}, nil
}

// ChangeRedisPassword 修改 Redis 密码。
func (s *Service) ChangeRedisPassword(req *database.ChangeDBPassword) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.ChangePassword(req.Value); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Value)
	item.Password = enc
	return s.repo.Update(item)
}

// LoadRedisPersistence 读取持久化配置。
func (s *Service) LoadRedisPersistence(instanceUuid string) (*database.RedisPersistenceView, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return nil, err
	}
	conf, err := executor.Config(`appendonly`, `appendfsync`, `save`)
	if err != nil {
		return nil, err
	}
	return &database.RedisPersistenceView{
		Appendonly:  conf[`appendonly`],
		Appendfsync: conf[`appendfsync`],
		Save:        conf[`save`],
	}, nil
}

// UpdateRedisPersistence 更新持久化配置。
func (s *Service) UpdateRedisPersistence(req *database.RedisPersistenceUpdate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := redisExecFrom(item)
	if err != nil {
		return err
	}
	updates := []struct {
		key, value string // 持久化配置项名与新值
	}{
		{`appendonly`, req.Appendonly},
		{`appendfsync`, req.Appendfsync},
		{`save`, req.Save},
	}
	for _, u := range updates {
		if strings.Compare(u.value, ``) == 0 {
			continue
		}
		if err := executor.SetConfig(u.key, u.value); err != nil {
			return err
		}
	}
	return nil
}
