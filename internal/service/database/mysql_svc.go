// mysql_svc.go MySQL/MariaDB 服务：数据库 CRUD、远端同步与账号元数据。
package database

import (
	"errors"

	database "cnb.cool/liumou.site/GoPanel/internal/model/database"
	dbrepo "cnb.cool/liumou.site/GoPanel/internal/repository/database"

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
			Id: r.Id, Name: r.Name, From: r.From, MysqlName: r.MysqlName,
			Format: r.Format, Collation: r.Collation, Username: r.Username,
			Permission: r.Permission, IsDelete: r.IsDelete, Description: r.Description,
			Created: r.Created,
		})
	}
	return views, total, nil
}

// CreateMysqlDB 创建 MySQL 数据库（可选同时建用户授权）。
func (s *Service) CreateMysqlDB(req *database.MysqlDBCreate) error {
	item, err := s.Get(req.Database)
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
	if req.Username != `` {
		permission := req.Permission
		if permission == `` {
			permission = `%`
		}
		if err := executor.CreateUser(req.Username, req.Password, permission, req.Name); err != nil {
			_ = executor.DropDatabase(req.Name)
			return err
		}
		// 落库账号与授权记录
		if err := saveMysqlUserCreds(item.Type, item.Name, req.Username, permission, req.Password, req.Description); err != nil {
			return err
		}
	}
	record := &database.DatabaseMysql{
		Name: req.Name, From: item.From, MysqlName: item.Name,
		Format: req.Format, Collation: req.Collation,
		Username: req.Username, Permission: req.Permission, Description: req.Description,
	}
	if req.Password != `` {
		enc, _ := encryptValue(req.Password)
		record.Password = enc
	}
	return s.mysql.Create(record)
}

// DeleteMysqlDB 删除 MySQL 数据库。
func (s *Service) DeleteMysqlDB(req *database.MysqlDBDelete) error {
	item, err := s.Get(req.Database)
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
	if req.Id != 0 {
		if err := s.mysql.Delete(req.Id); err != nil && !req.ForceDelete {
			return err
		}
	} else if err := s.mysql.DeleteByNames(item.Name); err != nil {
		return err
	}
	_ = s.grant.DeleteByDatabase(database.NormalizeType(item.Type), item.Name)
	return nil
}

// SyncMysqlFromRemote 同步实例内全部库到本地记录。
func (s *Service) SyncMysqlFromRemote(databaseName string) error {
	item, err := s.Get(databaseName)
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
	existing, err := s.mysql.ListAll(item.Name)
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
			Name: db.Name, From: item.From, MysqlName: item.Name,
			Format: db.Format, Collation: db.Collation, Permission: `%`,
		}
		if err := s.mysql.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdateMysqlDBDescription 更新库描述。
func (s *Service) UpdateMysqlDBDescription(id uint, desc string) error {
	return s.mysql.UpdateDescription(id, desc)
}

// saveMysqlUserCreds 保存 MySQL 账号与授权记录。
func saveMysqlUserCreds(dbType, instance, username, permission, password, description string) error {
	enc, _ := encryptValue(password)
	hosts := splitHosts(permission)
	for _, host := range hosts {
		user := &database.DatabaseUser{
			Type: dbType, Database: instance, Username: username,
			Host: host, Password: enc, Description: description,
		}
		if err := dbrepo.NewUser().Save(user); err != nil {
			return err
		}
	}
	return nil
}

// getMysqlRecord 取库记录（错误映射）。
func (s *Service) getMysqlRecord(instance, name string) (*database.DatabaseMysql, error) {
	record, err := s.mysql.GetByName(instance, name)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return record, nil
}
