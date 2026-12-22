// pg_user.go PostgreSQL 服务：用户与权限管理。
package database

import (
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// ListPgUsers 列出实例内全部用户。
func (s *Service) ListPgUsers(instanceUuid string) ([]*database.PostgresqlUserView, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	users, err := executor.ListUsers()
	if err != nil {
		return nil, err
	}
	// 实时用户缺失本地记录时补录，确保改密/删除等操作始终能取到 uuid
	if err := s.syncPgUserRecords(item, users); err != nil {
		return nil, err
	}
	metas, err := s.user.List(item.Type, item.Uuid, ``)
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
			view.Uuid = meta.Uuid
			view.Description = meta.Description
		}
		views = append(views, view)
	}
	return views, nil
}

// CreatePgUser 创建 PostgreSQL 用户。
func (s *Service) CreatePgUser(req *database.PostgresqlUserCreate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.CreateUserOnly(req.Username, req.Password); err != nil {
		return err
	}
	if req.SuperUser {
		if err := executor.ChangePrivileges(req.Username, true); err != nil {
			return err
		}
	}
	enc, _ := encryptValue(req.Password)
	user := &database.DatabaseUser{
		Type: item.Type, InstanceUuid: item.Uuid, Username: req.Username,
		Host: `localhost`, Password: enc,
	}
	return s.user.Save(user)
}

// ChangePgUserPassword 修改 PostgreSQL 用户密码。
func (s *Service) ChangePgUserPassword(req *database.PostgresqlUserPassword) error {
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	item, err := s.GetByUuid(meta.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.ChangePassword(meta.Username, req.Password); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	return s.user.UpdatePassword(meta.Uuid, enc, ``)
}

// ChangePgUserPrivileges 变更 PostgreSQL 用户超级权限。
func (s *Service) ChangePgUserPrivileges(req *database.PostgresqlPrivileges) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.ChangePrivileges(meta.Username, req.SuperUser); err != nil {
		return err
	}
	return s.user.UpdatePassword(meta.Uuid, meta.Password, req.Description)
}

// DeletePgUser 删除 PostgreSQL 用户。
func (s *Service) DeletePgUser(req *database.PostgresqlUserDelete) error {
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	item, err := s.GetByUuid(meta.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.DropUser(meta.Username); err != nil {
		return err
	}
	if err := s.user.Delete(meta.Uuid); err != nil {
		return err
	}
	return s.grant.DeleteByUser(item.Type, item.Uuid, meta.Uuid)
}
