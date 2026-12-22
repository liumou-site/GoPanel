// mysql_user.go MySQL/MariaDB 用户与授权服务。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// ListMysqlUsers 列出实例内全部账号。
func (s *Service) ListMysqlUsers(instanceUuid string) ([]*database.MysqlUserView, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	users, err := executor.ListUsers()
	if err != nil {
		return nil, err
	}
	// 实时账号缺失本地记录时补录，确保改密/编辑/删除等操作始终能取到 uuid
	if err := s.syncMysqlUserRecords(item, users); err != nil {
		return nil, err
	}
	// 合并本地描述信息（按 username@host 映射本地账号 uuid）
	metas, err := s.user.List(item.Type, item.Uuid, ``)
	if err != nil {
		return nil, err
	}
	metaMap := map[string]*database.DatabaseUser{}
	for _, m := range metas {
		metaMap[userMetaKey(m.Username, m.Host)] = m
	}
	views := make([]*database.MysqlUserView, 0, len(users))
	for _, u := range users {
		view := &database.MysqlUserView{Username: u.Username, Host: u.Host}
		if meta, ok := metaMap[userMetaKey(u.Username, u.Host)]; ok {
			view.Uuid = meta.Uuid
			view.Description = meta.Description
			view.IsDelete = meta.IsDelete
		}
		views = append(views, view)
	}
	return views, nil
}

// ListMysqlGrants 列出实例内全部授权（按用户 uuid 关联）。
func (s *Service) ListMysqlGrants(instanceUuid string) ([]*database.MysqlGrantView, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
	grants, err := executor.ListGrants()
	if err != nil {
		return nil, err
	}
	// 用本地账号记录把 username@host 映射为账号 uuid
	metas, err := s.user.List(item.Type, item.Uuid, ``)
	if err != nil {
		return nil, err
	}
	metaMap := map[string]string{}
	for _, m := range metas {
		metaMap[userMetaKey(m.Username, m.Host)] = m.Uuid
	}
	views := make([]*database.MysqlGrantView, 0, len(grants))
	for _, g := range grants {
		views = append(views, &database.MysqlGrantView{
			DBName: g.Database, UserUuid: metaMap[userMetaKey(g.Username, g.Host)],
		})
	}
	return views, nil
}

// CreateMysqlUser 创建账号并授权初始库。
func (s *Service) CreateMysqlUser(req *database.MysqlUserCreate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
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
	defer executor.Close()
	if err := executor.CreateUserOnly(req.Username, req.Host, req.Password); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	userUuid, err := s.ensureUserRecord(&database.EnsureUserParams{
		Type: item.Type, InstanceUuid: item.Uuid,
		Username: req.Username, Host: req.Host, PasswordEnc: enc, Description: req.Description,
	})
	if err != nil {
		return err
	}
	for _, dbName := range req.Dbs {
		if err := executor.GrantUser(dbName, req.Username, req.Host); err != nil {
			return err
		}
		record := &database.DatabaseGrant{
			Type: item.Type, InstanceUuid: item.Uuid, DBName: dbName, UserUuid: userUuid,
		}
		if err := s.grant.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdateMysqlUser 修改账号主机与描述。
func (s *Service) UpdateMysqlUser(req *database.MysqlUserUpdate) error {
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	item, err := s.GetByUuid(meta.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.RenameUser(meta.Username, meta.Host, req.NewHost); err != nil {
		return err
	}
	// 更新本地账号记录（按主键保存，保留 uuid 与关联授权）
	meta.Host = req.NewHost
	if strings.Compare(req.Description, ``) != 0 {
		meta.Description = req.Description
	}
	return s.user.Save(meta)
}

// ChangeMysqlUserPassword 修改账号密码。
func (s *Service) ChangeMysqlUserPassword(req *database.MysqlUserPassword) error {
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	item, err := s.GetByUuid(meta.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.ChangePassword(meta.Username, meta.Host, req.Password); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	return s.user.UpdatePassword(meta.Uuid, enc, ``)
}

// DeleteMysqlUser 删除账号。
func (s *Service) DeleteMysqlUser(req *database.MysqlUserDelete) error {
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	item, err := s.GetByUuid(meta.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.DropUser(meta.Username, meta.Host); err != nil {
		return err
	}
	// 清理本地账号与授权记录
	if err := s.user.Delete(meta.Uuid); err != nil {
		return err
	}
	return s.grant.DeleteByUser(item.Type, item.Uuid, meta.Uuid)
}

// GrantMysqlUser 授权账号访问库。
func (s *Service) GrantMysqlUser(req *database.MysqlGrantCreate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.GrantUser(req.Db, meta.Username, meta.Host); err != nil {
		return err
	}
	record := &database.DatabaseGrant{
		Type: item.Type, InstanceUuid: item.Uuid, DBName: req.Db, UserUuid: req.UserUuid,
	}
	return s.grant.Create(record)
}

// RevokeMysqlGrant 回收账号对库的授权。
func (s *Service) RevokeMysqlGrant(req *database.MysqlGrantDelete) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.RevokeGrant(req.Db, meta.Username, meta.Host); err != nil {
		return err
	}
	// 删除本地授权记录（按实例 + 库 + 用户 uuid）
	return s.grant.DeleteByOne(item.Type, item.Uuid, req.Db, req.UserUuid)
}

// ListMysqlGrantSummary 按库聚合授权账号（前端授权面板）。
func (s *Service) ListMysqlGrantSummary(instanceUuid string, dbNames []string) ([]*database.MysqlGrantSummary, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return nil, err
	}
	defer executor.Close()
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
