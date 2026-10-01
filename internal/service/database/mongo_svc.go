// mongo_svc.go MongoDB 服务：数据库 CRUD、同步、用户绑定与权限。
package database

import (
	database "cnb.cool/liumou.site/GoPanel/internal/model/database"
	"cnb.cool/liumou.site/GoPanel/internal/store"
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
	cli, err := (DBInfo{
		Type: item.Type, Address: item.Address, Port: item.Port,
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
			Id: r.Id, Name: r.Name, From: r.From, MongoName: r.MongodbName,
			Username: r.Username, IsDelete: r.IsDelete, Description: r.Description,
			Created: r.Created,
		})
	}
	return views, total, nil
}

// CreateMongoDB 创建 MongoDB 数据库并绑定账号。
func (s *Service) CreateMongoDB(req *database.MongodbDBCreate) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	if database.NormalizeType(item.Type) != database.TypeMongodb {
		return ErrUnsupportedType
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer client.cli.Disconnect(nil)
	if err := client.CreateDatabase(req.Name); err != nil {
		return err
	}
	if err := client.CreateUser(req.Name, req.Username, req.Password, req.Permission); err != nil {
		_ = client.DropDatabase(req.Name)
		return err
	}
	enc, _ := encryptValue(req.Password)
	record := &database.DatabaseMongodb{
		Name: req.Name, From: item.From, MongodbName: item.Name,
		Username: req.Username, Password: enc, Description: req.Description,
	}
	return s.mongo.Create(record)
}

// DeleteMongoDB 删除 MongoDB 数据库。
func (s *Service) DeleteMongoDB(req *database.MongodbDBDelete) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer client.cli.Disconnect(nil)
	if err := client.DropDatabase(req.Name); err != nil && !req.ForceDelete {
		return err
	}
	if req.Id != 0 {
		if err := s.mongo.Delete(req.Id); err != nil && !req.ForceDelete {
			return err
		}
	} else if err := s.mongo.DeleteByNames(item.Name); err != nil {
		return err
	}
	return nil
}

// SyncMongoFromRemote 同步实例内全部库到本地记录。
func (s *Service) SyncMongoFromRemote(databaseName string) error {
	item, err := s.Get(databaseName)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer client.cli.Disconnect(nil)
	dbs, err := client.ListDatabases()
	if err != nil {
		return err
	}
	existing, err := s.mongo.ListAll(item.Name)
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
			Name: name, From: item.From, MongodbName: item.Name,
		}
		if err := s.mongo.Create(record); err != nil {
			return err
		}
	}
	return nil
}

// UpdateMongoDBDescription 更新库描述。
func (s *Service) UpdateMongoDBDescription(id uint, desc string) error {
	return s.mongo.UpdateDescription(id, desc)
}

// BindMongoUser 绑定账号到 MongoDB 库（建用户并授权）。
func (s *Service) BindMongoUser(req *database.MongodbBind) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer client.cli.Disconnect(nil)
	if err := client.CreateUser(req.Name, req.Username, req.Password, `readWrite`); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	record, err := s.mongo.GetByName(item.Name, req.Name)
	if err == nil {
		record.Username = req.Username
		record.Password = enc
		return updateMongoRecord(record)
	}
	// 记录不存在则补建
	_ = s.mongo.Create(&database.DatabaseMongodb{
		Name: req.Name, From: item.From, MongodbName: item.Name,
		Username: req.Username, Password: enc,
	})
	return nil
}

// updateMongoRecord 更新库记录的绑定账号。
func updateMongoRecord(record *database.DatabaseMongodb) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	return dbx.Model(&database.DatabaseMongodb{}).
		Where(`id = ?`, record.Id).
		Updates(map[string]interface{}{`username`: record.Username, `password`: record.Password}).Error
}

// ChangeMongoPassword 修改 MongoDB 账号密码。
func (s *Service) ChangeMongoPassword(req *database.MongodbPassword) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer client.cli.Disconnect(nil)
	if err := client.ChangePassword(req.Name, req.Username, req.Password); err != nil {
		return err
	}
	enc, _ := encryptValue(req.Password)
	if record, err := s.mongo.GetByName(item.Name, req.Name); err == nil {
		record.Username = req.Username
		record.Password = enc
		return updateMongoRecord(record)
	}
	return nil
}

// ChangeMongoPrivileges 变更 MongoDB 账号权限。
func (s *Service) ChangeMongoPrivileges(req *database.MongodbPrivileges) error {
	item, err := s.Get(req.Database)
	if err != nil {
		return ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return err
	}
	defer client.cli.Disconnect(nil)
	return client.ChangePrivileges(req.Name, req.Username, req.Permission)
}

// LoadMongoPrivileges 读取 MongoDB 账号权限。
func (s *Service) LoadMongoPrivileges(databaseName, name, username string) (string, error) {
	item, err := s.Get(databaseName)
	if err != nil {
		return ``, ErrNotFound
	}
	client, err := mongoExecFrom(item)
	if err != nil {
		return ``, err
	}
	defer client.cli.Disconnect(nil)
	return client.LoadUserPrivileges(name, username)
}
