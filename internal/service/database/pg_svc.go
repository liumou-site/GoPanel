// pg_svc.go PostgreSQL 服务：数据库 CRUD 与远端同步。
package database

import (
	database "cnb.cool/liumou.site/GoPanel/internal/model/database"
)

// pgExecFrom 从实例记录构造 PostgreSQL 执行器。
func pgExecFrom(item *database.Database) (*pgExec, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return nil, err
	}
	timeout := item.Timeout
	if timeout == 0 {
		timeout = 30
	}
	if item.From == database.FromLocal {
		return &pgExec{container: item.Address, password: pass, timeout: timeout}, nil
	}
	db, err := (DBInfo{
		Type: item.Type, Address: item.Address, Port: item.Port,
		InitialDB: item.InitialDB, Username: item.Username, Password: pass, Timeout: timeout,
		SSL: item.SSL, RootCert: item.RootCert, ClientKey: item.ClientKey,
		ClientCert: item.ClientCert, SkipVerify: item.SkipVerify,
	}).OpenSQL()
	if err != nil {
		return nil, err
	}
	return &pgExec{db: db, timeout: timeout}, nil
}

// LoadPgDBs 分页查询 PostgreSQL 库记录。
func (s *Service) LoadPgDBs(query *database.PgQueryRequest) ([]*database.PostgresqlDBView, int64, error) {
	if query == nil {
		query = &database.PgQueryRequest{Page: 1, Size: 20}
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size == 0 {
		query.Size = 20
	}
	rows, total, err := s.pg.List(query)
	if err != nil {
		return nil, 0, err
	}
	views := make([]*database.PostgresqlDBView, 0, len(rows))
	for _, r := range rows {
		views = append(views, &database.PostgresqlDBView{
			Id: r.Id, Name: r.Name, From: r.From, PgName: r.PostgresqlName,
			Format: r.Format, Username: r.Username, SuperUser: r.SuperUser,
			IsDelete: r.IsDelete, Description: r.Description, Created: r.Created,
		})
	}
	return views, total, nil
}

// CreatePgDB 创建 PostgreSQL 数据库（可选同时建用户授权）。
func (s *Service) CreatePgDB(req *database.PostgresqlDBCreate) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	if database.NormalizeType(item.Type) != database.TypePostgresql {
		return ErrUnsupportedType
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.CreateDatabase(req.Name); err != nil {
		return err
	}
	if req.Username != `` {
		if err := executor.CreateUser(req.Username, req.Password, req.Name, req.SuperUser); err != nil {
			_ = executor.DropDatabase(req.Name)
			return err
		}
		enc, _ := encryptValue(req.Password)
		user := &database.DatabaseUser{
			Type: item.Type, Database: item.Name, Username: req.Username,
			Host: `localhost`, Password: enc, Description: req.Description,
		}
		if err := s.user.Save(user); err != nil {
			return err
		}
	}
	record := &database.DatabasePostgresql{
		Name: req.Name, From: item.From, PostgresqlName: item.Name,
		Format: req.Format, Username: req.Username, SuperUser: req.SuperUser,
		Description: req.Description,
	}
	if req.Password != `` {
		enc, _ := encryptValue(req.Password)
		record.Password = enc
	}
	return s.pg.Create(record)
}

// DeletePgDB 删除 PostgreSQL 数据库。
func (s *Service) DeletePgDB(req *database.PostgresqlDBDelete) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	if err := executor.DropDatabase(req.Name); err != nil && !req.ForceDelete {
		return err
	}
	if req.Id != 0 {
		if err := s.pg.Delete(req.Id); err != nil && !req.ForceDelete {
			return err
		}
	} else if err := s.pg.DeleteByNames(item.Name); err != nil {
		return err
	}
	_ = s.grant.DeleteByDatabase(database.NormalizeType(item.Type), item.Name)
	return nil
}

// SyncPgFromRemote 同步实例内全部库到本地记录。
func (s *Service) SyncPgFromRemote(databaseName string) error {
	item, err := s.Get(databaseName)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	dbs, err := executor.SyncDatabases()
	if err != nil {
		return err
	}
	existing, err := s.pg.ListAll(item.Name)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, name := range existing {
		have[name.Name] = true
	}
	for _, name := range dbs {
		if have[name] {
			continue
		}
		record := &database.DatabasePostgresql{
			Name: name, From: item.From, PostgresqlName: item.Name,
			Format: `UTF8`,
		}
		if err := s.pg.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePgDBDescription 更新库描述。
func (s *Service) UpdatePgDBDescription(id uint, desc string) error {
	return s.pg.UpdateDescription(id, desc)
}
