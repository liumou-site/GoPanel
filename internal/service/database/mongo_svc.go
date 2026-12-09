// mongo_svc.go MongoDB 服务：数据库 CRUD、同步、用户绑定与权限。
package database

import (
	"context"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// mongoExecFrom 从实例记录构造 MongoDB 客户端（local 经映射端口直连）。
func mongoExecFrom(item *database.Database) (*mongoClient, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return nil, err
	}
	timeout := item.Timeout
	if timeout == 0 {
		timeout = 30
	}
	addr := item.Address
	if strings.Compare(item.From, database.FromLocal) == 0 {
		// 容器名只在 docker network 内可解析，宿主机侧统一走映射端口（与终端直连口径一致）
		addr = `127.0.0.1`
	}
	cli, err := (DBInfo{
		Type: item.Type, Address: addr, Port: item.Port,
		InitialDB: item.InitialDB, Username: item.Username, Password: pass, Timeout: timeout,
		SSL: item.SSL, RootCert: item.RootCert, ClientKey: item.ClientKey,
		ClientCert: item.ClientCert, SkipVerify: item.SkipVerify,
	}).OpenMongo()
	if err != nil {
		return nil, err
	}
	return &mongoClient{cli: cli, timeout: timeout}, nil
}

// LoadMongoDBs 分页查询 MongoDB 库记录。
func (s *Service) LoadMongoDBs(query *database.MongoQueryRequest) ([]*database.MongodbDBView, int64, error) {
	if query == nil {
		query = &database.MongoQueryRequest{Page: 1, Size: 20}
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size == 0 {
		query.Size = 20
	}
	rows, total, err := s.mongo.List(query)
	if err != nil {
		return nil, 0, err
	}
	views := make([]*database.MongodbDBView, 0, len(rows))
	for _, r := range rows {
		views = append(views, &database.MongodbDBView{
			Id: r.Id, Uuid: r.Uuid, Name: r.Name, From: r.From, InstanceUuid: r.InstanceUuid,
			UserUuid: r.UserUuid, IsDelete: r.IsDelete, Description: r.Description,
			Created: r.Created,
		})
	}
	return views, total, nil
}

// CreateMongoDB 创建 MongoDB 数据库并绑定账号。
func (s *Service) CreateMongoDB(req *database.MongodbDBCreate) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	if strings.Compare(database.NormalizeType(item.Type), database.TypeMongodb) != 0 {
		return ErrUnsupportedType
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	if err := client.CreateDatabase(req.Name); err != nil {
		return err
	}
	userUuid := ``
	if strings.Compare(req.Username, ``) != 0 {
		if err := client.CreateUser(req.Name, req.Username, req.Password, req.Permission); err != nil {
			_ = client.DropDatabase(req.Name)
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
	enc, _ := encryptValue(req.Password)
	record := &database.DatabaseMongodb{
		Name: req.Name, From: item.From, InstanceUuid: item.Uuid,
		UserUuid: userUuid, Password: enc, Description: req.Description,
	}
	return s.mongo.Create(record)
}

// DeleteMongoDB 删除 MongoDB 数据库。
func (s *Service) DeleteMongoDB(req *database.MongodbDBDelete) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	if err := client.DropDatabase(req.Name); err != nil && !req.ForceDelete {
		return err
	}
	if strings.Compare(req.Uuid, ``) != 0 {
		if err := s.mongo.Delete(req.Uuid); err != nil && !req.ForceDelete {
			return err
		}
	}
	return s.grant.DeleteByInstance(database.NormalizeType(item.Type), item.Uuid)
}

// SyncMongoFromRemote 同步实例内全部库到本地记录。
func (s *Service) SyncMongoFromRemote(instanceUuid string) error {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	dbs, err := client.ListDatabases()
	if err != nil {
		return err
	}
	existing, err := s.mongo.ListAll(item.Uuid)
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
		record := &database.DatabaseMongodb{
			Name: name, From: item.From, InstanceUuid: item.Uuid,
		}
		if err := s.mongo.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdateMongoDBDescription 按 uuid 更新库描述。
func (s *Service) UpdateMongoDBDescription(uuid, desc string) error {
	return s.mongo.UpdateDescription(uuid, desc)
}

// BindMongoUser 绑定已有账号到 MongoDB 库（账号按 uuid 解析出用户名密码）。
func (s *Service) BindMongoUser(req *database.MongodbBind) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	pass, err := decryptValue(meta.Password)
	if err != nil {
		return err
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	if err := client.CreateUser(req.Name, meta.Username, pass, `readWrite`); err != nil {
		return err
	}
	record, err := s.mongo.GetByInstance(item.Uuid, req.Name)
	if err != nil {
		_ = s.mongo.Create(&database.DatabaseMongodb{
			Name: req.Name, From: item.From, InstanceUuid: item.Uuid,
			UserUuid: req.UserUuid, Password: meta.Password,
		})
		return nil
	}
	return s.mongo.UpdateAccount(record.Uuid, req.UserUuid, meta.Password)
}

// ChangeMongoPassword 修改 MongoDB 账号密码。
func (s *Service) ChangeMongoPassword(req *database.MongodbPassword) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	if err := client.ChangePassword(req.Name, meta.Username, req.Password); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	return s.user.UpdatePassword(meta.Uuid, enc, ``)
}

// ChangeMongoPrivileges 变更 MongoDB 账号权限。
func (s *Service) ChangeMongoPrivileges(req *database.MongodbPrivileges) error {
	item, err := s.GetByUuid(req.InstanceUuid)
	if err != nil {
		return ErrNotFound
	}
	meta, err := s.user.GetByUuid(req.UserUuid)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	return client.ChangePrivileges(req.Name, meta.Username, req.Permission)
}

// LoadMongoPrivileges 读取 MongoDB 账号权限（账号按 uuid 解析）。
func (s *Service) LoadMongoPrivileges(instanceUuid, dbName, userUuid string) (string, error) {
	item, err := s.GetByUuid(instanceUuid)
	if err != nil {
		return ``, ErrNotFound
	}
	meta, err := s.user.GetByUuid(userUuid)
	if err != nil {
		return ``, ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return ``, err
	}
	defer func() { _ = client.cli.Disconnect(context.Background()) }()
	return client.LoadUserPrivileges(dbName, meta.Username)
}
