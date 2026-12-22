// pg_svc.go PostgreSQL 服务：数据库 CRUD 与远端同步。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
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
	if strings.Compare(item.From, database.FromLocal) == 0 {
		return &pgExec{container: item.Address, endpoint: item.EngineEndpoint, password: pass, timeout: timeout}, nil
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
			Id: r.Id, Uuid: r.Uuid, Name: r.Name, From: r.From, InstanceUuid: r.InstanceUuid,
			Format: r.Format, UserUuid: r.UserUuid, SuperUser: r.SuperUser,
			IsDelete: r.IsDelete, Description: r.Description, Created: r.Created,
		})
	}
	return views, total, nil
}

// CreatePgDB 创建 PostgreSQL 数据库（可选同时建用户授权）。
func (s *Service) CreatePgDB(req *database.PostgresqlDBCreate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	if strings.Compare(database.NormalizeType(item.Type), database.TypePostgresql) != 0 {
		return ErrUnsupportedType
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.CreateDatabase(req.Name); err != nil {
		return err
	}
	userUuid := ``
	if strings.Compare(req.Username, ``) != 0 {
		if err := executor.CreateUser(req.Username, req.Password, req.Name, req.SuperUser); err != nil {
			_ = executor.DropDatabase(req.Name)
			return err
		}
		enc, _ := encryptValue(req.Password)
		user := &database.DatabaseUser{
			Type: item.Type, InstanceUuid: item.Uuid, Username: req.Username,
			Host: `localhost`, Password: enc, Description: req.Description,
		}
		if err := s.user.Save(user); err != nil {
			return err
		}
		saved, err := s.user.GetBy(item.Type, item.Uuid, req.Username, `localhost`)
		if err != nil {
			return err
		}
		userUuid = saved.Uuid
	}
	record := &database.DatabasePostgresql{
		Name: req.Name, From: item.From, InstanceUuid: item.Uuid,
		Format: req.Format, UserUuid: userUuid, SuperUser: req.SuperUser,
		Description: req.Description,
	}
	if strings.Compare(req.Password, ``) != 0 {
		record.Password, _ = encryptValue(req.Password)
	}
	return s.pg.Create(record)
}

// DeletePgDB 删除 PostgreSQL 数据库。
func (s *Service) DeletePgDB(req *database.PostgresqlDBDelete) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	if err := executor.DropDatabase(req.Name); err != nil && !req.ForceDelete {
		return err
	}
	if strings.Compare(req.Uuid, ``) != 0 {
		if err := s.pg.Delete(req.Uuid); err != nil && !req.ForceDelete {
			return err
		}
	}
	return s.grant.DeleteByInstance(database.NormalizeType(item.Type), item.Uuid)
}

// SyncPgFromRemote 同步实例内全部库到本地记录。
func (s *Service) SyncPgFromRemote(instanceUuid string) error {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return ErrNotFound
	}
	executor, err := pgExecFrom(item)
	if err != nil {
		return err
	}
	defer executor.Close()
	dbs, err := executor.SyncDatabases()
	if err != nil {
		return err
	}
	existing, err := s.pg.ListAll(item.Uuid)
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
			Name: name, From: item.From, InstanceUuid: item.Uuid,
			Format: `UTF8`,
		}
		if err := s.pg.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePgDBDescription 按 uuid 更新库描述。
func (s *Service) UpdatePgDBDescription(uuid, desc string) error {
	return s.pg.UpdateDescription(uuid, desc)
}
