// pg_user.go PostgreSQL 服务：用户与权限管理。
package database

import (
	database "cnb.cool/liumou.site/GoPanel/internal/model/database"
)

// ListPgUsers 列出实例内全部用户。
func (s *Service) ListPgUsers(databaseName string) ([]*database.PostgresqlUserView, error) {
	item, err := s.Get(databaseName)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return nil, err
	}
	users, err := executor.ListUsers()
	if err != nil {
		return nil, err
	}
	metas, err := s.user.List(item.Type, item.Name, ``)
	if err != nil {
		return nil, err
	}
	metaMap := map[string]*database.DatabaseUser{}
	for _, m := range metas {
		metaMap[m.Username] = m
	}
	views := make([]*database.PostgresqlUserView, 0, len(users))
	for _, u := range users {
		view := &database.PostgresqlUserView{Username: u.Username, SuperUser: u.SuperUser}
		if meta, ok := metaMap[u.Username]; ok {
			view.Description = meta.Description
		}
		views = append(views, view)
	}
	return views, nil
}

// CreatePgUser 创建 PostgreSQL 用户。
func (s *Service) CreatePgUser(databaseName, username, password string, superUser bool) error {
	item, err := s.Get(databaseName)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.CreateUserOnly(username, password); err != nil {
		return err
	}
	if superUser {
		if err := executor.ChangePrivileges(username, true); err != nil {
			return err
		}
	}
	enc, _ := encryptValue(password)
	user := &database.DatabaseUser{
		Type: item.Type, Database: item.Name, Username: username,
		Host: `localhost`, Password: enc,
	}
	return s.user.Save(user)
}

// ChangePgUserPassword 修改 PostgreSQL 用户密码。
func (s *Service) ChangePgUserPassword(databaseName, username, password string) error {
	item, err := s.Get(databaseName)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.ChangePassword(username, password); err != nil {
		return err
	}
	enc, _ := encryptValue(password)
	if meta, err := s.user.GetBy(item.Type, item.Name, username, `localhost`); err == nil {
		return s.user.UpdatePassword(meta.Id, enc, ``)
	}
	user := &database.DatabaseUser{
		Type: item.Type, Database: item.Name, Username: username,
		Host: `localhost`, Password: enc,
	}
	return s.user.Save(user)
}

// ChangePgUserPrivileges 变更 PostgreSQL 用户超级权限。
func (s *Service) ChangePgUserPrivileges(req *database.PostgresqlPrivileges) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.ChangePrivileges(req.Username, req.SuperUser); err != nil {
		return err
	}
	if meta, err := s.user.GetBy(item.Type, item.Name, req.Username, `localhost`); err == nil {
		meta.Description = req.Description
		return s.user.UpdatePassword(meta.Id, meta.Password, req.Description)
	}
	return nil
}

// DeletePgUser 删除 PostgreSQL 用户。
func (s *Service) DeletePgUser(databaseName, username string) error {
	item, err := s.Get(databaseName)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.DropUser(username); err != nil {
		return err
	}
	if meta, err := s.user.GetBy(item.Type, item.Name, username, `localhost`); err == nil {
		_ = s.user.Delete(meta.Id)
	}
	return nil
}
