// mysql_svc.go MySQL/MariaDB 服务：数据库 CRUD、远端同步与账号元数据。
package database

import (
	"errors"

	database "cnb.cool/liumou.site/GoPanel/internal/model/database"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
)

// mysqlExecFrom 从实例记录构造 MySQL 执行器（remote 直连 / local 容器）。
func mysqlExecFrom(item *database.Database) (*mysqlExec, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return nil, err
	}
	timeout := item.Timeout
	if timeout == 0 {
		timeout = 30
	}
	if item.From == database.FromLocal {
		return &mysqlExec{container: item.Address, password: pass, version: item.Version, timeout: timeout}, nil
	}
	db, err := (DBInfo{
		Type: item.Type, Address: item.Address, Port: item.Port,
		Username: item.Username, Password: pass, Timeout: timeout,
		SSL: item.SSL, RootCert: item.RootCert, ClientKey: item.ClientKey,
		ClientCert: item.ClientCert, SkipVerify: item.SkipVerify,
	}).OpenSQL()
	if err != nil {
		return nil, err
	}
	return &mysqlExec{db: db, version: item.Version, timeout: timeout}, nil
}

// LoadMysqlDBs 分页查询 MySQL 库记录。
func (s *Service) LoadMysqlDBs(query *database.MysqlQueryRequest) ([]*database.MysqlDBView, int64, error) {
	if query == nil {
		query = &database.MysqlQueryRequest{Page: 1, Size: 20}
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size == 0 {
		query.Size = 20
	}
	rows, total, err := s.mysql.List(query)
	if err != nil {
		return nil, 0, err
	}
	views := make([]*database.MysqlDBView, 0, len(rows))
	for _, r := range rows {
		views = append(views, &database.MysqlDBView{
			Id: r.Id, Uuid: r.Uuid, Name: r.Name, From: r.From, InstanceUuid: r.InstanceUuid,
			Format: r.Format, Collation: r.Collation, UserUuid: r.UserUuid,
			Permission: r.Permission, IsDelete: r.IsDelete, Description: r.Description,
			Created: r.Created,
		})
	}
	return views, total, nil
}

// CreateMysqlDB 创建 MySQL 数据库（可选同时建用户授权）。
func (s *Service) CreateMysqlDB(req *database.MysqlDBCreate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	if database.NormalizeType(item.Type) != database.TypeMySQL {
		return ErrUnsupportedType
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.CreateDatabase(req.Name, req.Format, req.Collation); err != nil {
		return err
	}
	userUuid := ``
	if req.Username != `` {
		permission := req.Permission
		if permission == `` {
			permission = `%`
		}
		if err := executor.CreateUser(req.Username, req.Password, permission, req.Name); err != nil {
			_ = executor.DropDatabase(req.Name)
			return err
		}
		enc, _ := encryptValue(req.Password)
		// 落库账号记录，取回账号 uuid
		if userUuid, err = s.ensureUserRecord(&database.EnsureUserParams{
			Type: item.Type, InstanceUuid: item.Uuid,
			Username: req.Username, Host: firstHost(permission), PasswordEnc: enc, Description: req.Description,
		}); err != nil {
			return err
		}
		// 落库授权记录
		grant := &database.DatabaseGrant{
			Type: item.Type, InstanceUuid: item.Uuid, DBName: req.Name, UserUuid: userUuid,
		}
		_ = s.grant.Create(grant)
	}
	record := &database.DatabaseMysql{
		Name: req.Name, From: item.From, InstanceUuid: item.Uuid,
		Format: req.Format, Collation: req.Collation,
		UserUuid: userUuid, Permission: req.Permission, Description: req.Description,
	}
	if req.Password != `` {
		record.Password, _ = encryptValue(req.Password)
	}
	return s.mysql.Create(record)
}

// DeleteMysqlDB 删除 MySQL 数据库。
func (s *Service) DeleteMysqlDB(req *database.MysqlDBDelete) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.DropDatabase(req.Name); err != nil && !req.ForceDelete {
		return err
	}
	if req.Uuid != `` {
		if err := s.mysql.Delete(req.Uuid); err != nil && !req.ForceDelete {
			return err
		}
	}
	return s.grant.DeleteByInstance(database.NormalizeType(item.Type), item.Uuid)
}

// SyncMysqlFromRemote 同步实例内全部库到本地记录。
func (s *Service) SyncMysqlFromRemote(instanceUuid string) error {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := mysqlExecFrom(item)
	if err != nil {
		return err
	}
	dbs, err := executor.SyncDatabases()
	if err != nil {
		return err
	}
	// 本地已有记录（不回写已删除/已存在的库名）
	existing, err := s.mysql.ListAll(item.Uuid)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, name := range existing {
		have[name.Name] = true
	}
	for _, db := range dbs {
		if have[db.Name] {
			continue
		}
		record := &database.DatabaseMysql{
			Name: db.Name, From: item.From, InstanceUuid: item.Uuid,
			Format: db.Format, Collation: db.Collation, Permission: `%`,
		}
		if err := s.mysql.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdateMysqlDBDescription 按 uuid 更新库描述。
func (s *Service) UpdateMysqlDBDescription(uuid, desc string) error {
	return s.mysql.UpdateDescription(uuid, desc)
}

// getMysqlRecord 按实例 uuid + 库名取库记录（错误映射）。
func (s *Service) getMysqlRecord(instanceUuid, name string) (*database.DatabaseMysql, error) {
	record, err := s.mysql.GetByInstance(instanceUuid, name)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return record, nil
}
