// service_conn.go 数据库实例连接测试。
package database

import (
	"context"

	database "cnb.cool/liumou_site/Panel/GoPanel/internal/model/database"
)

// Check 连接测试。
func (s *Service) Check(req *database.DBCheck) error {
	info := DBInfo{
		Type:       req.Type,
		Address:    req.Address,
		Port:       req.Port,
		InitialDB:  req.InitialDB,
		Username:   req.Username,
		Password:   req.Password,
		SSL:        req.SSL,
		RootCert:   req.RootCert,
		ClientKey:  req.ClientKey,
		ClientCert: req.ClientCert,
		SkipVerify: req.SkipVerify,
		Timeout:    req.Timeout,
	}
	return s.ping(info)
}

// ping 按类型探测连接。
func (s *Service) ping(info DBInfo) error {
	switch database.NormalizeType(info.Type) {
	case database.TypeMySQL, database.TypePostgresql:
		db, err := info.OpenSQL()
		if err != nil {
			return err
		}
		_ = db.Close()
		return nil
	case database.TypeRedis:
		cli, err := info.OpenRedis()
		if err != nil {
			return err
		}
		_ = cli.Close()
		return nil
	case database.TypeMongodb:
		cli, err := info.OpenMongo()
		if err != nil {
			return err
		}
		_ = cli.Disconnect(context.Background())
		return nil
	default:
		return ErrUnsupportedType
	}
}
