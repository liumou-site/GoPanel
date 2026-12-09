// service_conn.go 数据库实例连接测试。
package database

import (
	"context"
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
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
	err := s.ping(info)
	if err != nil {
		// MySQL/MariaDB 免密 unix_socket 认证失败（1698/28000）时，给出可操作提示：
		// 指明 root 走 socket、探测到的本机 socket 路径、需以 root 运行。
		if strings.Compare(database.NormalizeType(req.Type), database.TypeMySQL) == 0 ||
			strings.Compare(database.NormalizeType(req.Type), database.TypeMariaDB) == 0 {
			return wrapMysqlAuthHint(err, DetectMySQLSocket(), req.Password)
		}
	}
	return err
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
