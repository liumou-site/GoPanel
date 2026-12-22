// user_sync.go 实例内数据库用户同步到面板元数据记录。
//
// 账号列表展示的是实例内实时账号，但改密 / 编辑 / 删除等操作依赖面板本地
// DatabaseUser 记录的 UUID。远程纳管实例上既有的账号（或直接由 SQL 创建的
// 账号）可能没有本地记录，这里补齐缺失记录（保留已有描述与密文），并供
// 「同步实例内账号/用户」按钮显式触发。
package database

import (
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// userMetaKey 账号本地元数据唯一键（用户名@主机）。
func userMetaKey(username, host string) string {
	return username + `@` + host
}

// syncMysqlUserRecords 把实例内 MySQL 账号补录为本地元数据记录（缺失才创建）。
func (s *Service) syncMysqlUserRecords(item *database.Database, users []MysqlUserItem) error {
	metas, err := s.user.List(item.Type, item.Uuid, ``)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, m := range metas {
		have[userMetaKey(m.Username, m.Host)] = true
	}
	for _, u := range users {
		key := userMetaKey(u.Username, u.Host)
		if have[key] {
			continue
		}
		user := &database.DatabaseUser{
			Type: item.Type, InstanceUuid: item.Uuid,
			Username: u.Username, Host: u.Host,
		}
		if err := s.user.Save(user); err != nil {
			return err
		}
		have[key] = true
	}
	return nil
}

// syncPgUserRecords 把实例内 PostgreSQL 用户补录为本地元数据记录（缺失才创建）。
func (s *Service) syncPgUserRecords(item *database.Database, users []PgUserItem) error {
	metas, err := s.user.List(item.Type, item.Uuid, ``)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, m := range metas {
		have[m.Username] = true
	}
	for _, u := range users {
		if have[u.Username] {
			continue
		}
		user := &database.DatabaseUser{
			Type: item.Type, InstanceUuid: item.Uuid,
			Username: u.Username, Host: `localhost`,
		}
		if err := s.user.Save(user); err != nil {
			return err
		}
		have[u.Username] = true
	}
	return nil
}

// SyncMysqlUsersFromRemote 同步实例内全部 MySQL 账号到本地元数据记录。
func (s *Service) SyncMysqlUsersFromRemote(instanceUuid string) error {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	users, err := executor.ListUsers()
	if err != nil {
		return err
	}
	return s.syncMysqlUserRecords(item, users)
}

// SyncPgUsersFromRemote 同步实例内全部 PostgreSQL 用户到本地元数据记录。
func (s *Service) SyncPgUsersFromRemote(instanceUuid string) error {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	users, err := executor.ListUsers()
	if err != nil {
		return err
	}
	return s.syncPgUserRecords(item, users)
}
