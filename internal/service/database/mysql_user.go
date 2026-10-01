// mysql_user.go MySQL/MariaDB 用户与授权服务。
package database

import (
	database "cnb.cool/liumou.site/GoPanel/internal/model/database"
)

// ListMysqlUsers 列出实例内全部账号。
func (s *Service) ListMysqlUsers(databaseName string) ([]*database.MysqlUserView, error) {
	item, err := s.Get(databaseName)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	users, err := executor.ListUsers()
	if err != nil {
		return nil, err
	}
	// 合并本地描述信息
	metas, err := s.user.List(item.Type, item.Name, ``)
	if err != nil {
		return nil, err
	}
	metaMap := map[string]*database.DatabaseUser{}
	for _, m := range metas {
		metaMap[m.Username+`@`+m.Host] = m
	}
	views := make([]*database.MysqlUserView, 0, len(users))
	for _, u := range users {
		view := &database.MysqlUserView{Username: u.Username, Host: u.Host}
		if meta, ok := metaMap[u.Username+`@`+u.Host]; ok {
			view.Description = meta.Description
			view.IsDelete = meta.IsDelete
		}
		views = append(views, view)
	}
	return views, nil
}

// ListMysqlGrants 列出实例内全部授权。
func (s *Service) ListMysqlGrants(databaseName string) ([]*database.MysqlGrantView, error) {
	item, err := s.Get(databaseName)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	grants, err := executor.ListGrants()
	if err != nil {
		return nil, err
	}
	views := make([]*database.MysqlGrantView, 0, len(grants))
	for _, g := range grants {
		views = append(views, &database.MysqlGrantView{
			Database: g.Database, Username: g.Username, Host: g.Host,
		})
	}
	return views, nil
}

// CreateMysqlUser 创建账号并授权初始库。
func (s *Service) CreateMysqlUser(req *database.MysqlUserCreate) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	if IsMysqlSystemUser(req.Username) {
		return ErrInvalidInput
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.CreateUserOnly(req.Username, req.Host, req.Password); err != nil {
		return err
	}
	for _, dbName := range req.Dbs {
		if err := executor.GrantUser(dbName, req.Username, req.Host); err != nil {
			return err
		}
		record := &database.DatabaseGrant{
			Type: item.Type, Database: item.Name, DBName: dbName,
			Username: req.Username, Host: req.Host,
		}
		if err := s.grant.Create(record); err != nil {
			return err
		}
	}
	return saveMysqlUserCreds(item.Type, item.Name, req.Username, req.Host, req.Password, req.Description)
}

// UpdateMysqlUser 修改账号主机与描述。
func (s *Service) UpdateMysqlUser(req *database.MysqlUserUpdate) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.RenameUser(req.Username, req.Host, req.NewHost); err != nil {
		return err
	}
	// 迁移本地账号记录与授权记录
	if meta, err := s.user.GetBy(item.Type, item.Name, req.Username, req.Host); err == nil {
		meta.Host = req.NewHost
		if req.Description != `` {
			meta.Description = req.Description
		}
		_ = s.user.Delete(meta.Id)
		meta.Id = 0
		meta.Created = 0
		if err := s.user.Save(meta); err != nil {
			return err
		}
	}
	if grants, err := s.grant.ListByUser(item.Type, item.Name, req.Username, req.Host); err == nil {
		for _, g := range grants {
			_ = s.grant.Delete(item.Type, item.Name, g.DBName, g.Username, g.Host)
			ng := &database.DatabaseGrant{
				Type: g.Type, Database: g.Database, DBName: g.DBName,
				Username: g.Username, Host: req.NewHost,
			}
			_ = s.grant.Create(ng)
		}
	}
	return nil
}

// ChangeMysqlUserPassword 修改账号密码。
func (s *Service) ChangeMysqlUserPassword(req *database.MysqlUserPassword) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.ChangePassword(req.Username, req.Host, req.Password); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	if meta, err := s.user.GetBy(item.Type, item.Name, req.Username, req.Host); err == nil {
		return s.user.UpdatePassword(meta.Id, enc, ``)
	}
	// 无本地记录时补建（记录密码元数据）
	return saveMysqlUserCreds(item.Type, item.Name, req.Username, req.Host, req.Password, ``)
}

// DeleteMysqlUser 删除账号。
func (s *Service) DeleteMysqlUser(req *database.MysqlUserDelete) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.DropUser(req.Username, req.Host); err != nil {
		return err
	}
	if meta, err := s.user.GetBy(item.Type, item.Name, req.Username, req.Host); err == nil {
		_ = s.user.Delete(meta.Id)
	}
	if grants, err := s.grant.ListByUser(item.Type, item.Name, req.Username, req.Host); err == nil {
		for _, g := range grants {
			_ = s.grant.Delete(item.Type, item.Name, g.DBName, g.Username, g.Host)
		}
	}
	return nil
}

// GrantMysqlUser 授权账号访问库。
func (s *Service) GrantMysqlUser(req *database.MysqlGrantCreate) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.GrantUser(req.Db, req.Username, req.Host); err != nil {
		return err
	}
	record := &database.DatabaseGrant{
		Type: item.Type, Database: item.Name, DBName: req.Db,
		Username: req.Username, Host: req.Host,
	}
	return s.grant.Create(record)
}

// RevokeMysqlGrant 回收账号对库的授权。
func (s *Service) RevokeMysqlGrant(req *database.MysqlGrantDelete) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.RevokeGrant(req.Db, req.Username, req.Host); err != nil {
		return err
	}
	return s.grant.Delete(item.Type, item.Name, req.Db, req.Username, req.Host)
}

// ListMysqlGrantSummary 按库聚合授权账号（前端授权面板）。
func (s *Service) ListMysqlGrantSummary(databaseName string, dbNames []string) ([]*database.MysqlGrantSummary, error) {
	item, err := s.Get(databaseName)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	grants, err := executor.ListGrants()
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, n := range dbNames {
		want[n] = true
	}
	byDB := map[string][]string{}
	for _, g := range grants {
		if len(want) > 0 && !want[g.Database] {
			continue
		}
		byDB[g.Database] = append(byDB[g.Database], g.Username+`@`+g.Host)
	}
	out := make([]*database.MysqlGrantSummary, 0, len(byDB))
	for db, users := range byDB {
		out = append(out, &database.MysqlGrantSummary{DbName: db, Users: users})
	}
	return out, nil
}
