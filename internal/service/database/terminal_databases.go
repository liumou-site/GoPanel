// terminal_databases.go 直读实例内真实库名（终端「切换库」下拉数据源）。
//
// 不依赖面板库记录（可能滞后），直接查 information_schema / pg_database /
// listDatabases；容器实例的 Address 是容器名，改走宿主机映射端口 127.0.0.1。
// 三种来源（本机容器 / 宿主机安装 / 远程）走同一条直连路径。
package database

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// ListTerminalDatabases 列出实例内可切换的库名（Redis 为库编号）。
func (s *Service) ListTerminalDatabases(uuid string) ([]string, error) {
	item, err := s.GetByUuid(uuid)
	if err != nil || strings.Compare(item.Uuid, ``) == 0 {
		return nil, ErrNotFound
	}
	switch database.NormalizeType(item.Type) {
	case database.TypeMySQL:
		return terminalMysqlDatabases(item)
	case database.TypePostgresql:
		return terminalPgDatabases(item)
	case database.TypeMongodb:
		return terminalMongoDatabases(item)
	case database.TypeRedis:
		return terminalRedisDatabases(), nil
	default:
		return nil, ErrUnsupportedType
	}
}

// terminalInstanceInfo 构造直连信息。证书字段在落库时加密，这里解密还原。
func terminalInstanceInfo(item *database.Database) (DBInfo, error) {
	pass, err := decryptValue(item.Password)
	if err != nil {
		return DBInfo{}, err
	}
	rootCert, _ := decryptValue(item.RootCert)
	clientKey, _ := decryptValue(item.ClientKey)
	clientCert, _ := decryptValue(item.ClientCert)
	addr := item.Address
	if strings.Compare(item.From, database.FromLocal) == 0 {
		addr = `127.0.0.1` // 容器名只在 docker network 内可解析，宿主机走映射端口
	}
	return DBInfo{
		Type: item.Type, Address: addr, Port: item.Port,
		InitialDB: item.InitialDB, Username: item.Username, Password: pass,
		SSL: item.SSL, RootCert: rootCert, ClientKey: clientKey,
		ClientCert: clientCert, SkipVerify: item.SkipVerify, Timeout: item.Timeout,
	}, nil
}

// terminalMysqlDatabases MySQL/MariaDB 业务库（含 unix socket 免密实例）。
func terminalMysqlDatabases(item *database.Database) ([]string, error) {
	info, err := terminalInstanceInfo(item)
	if err != nil {
		return nil, err
	}
	db, err := info.OpenSQL()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return queryTerminalNames(db,
		`SELECT schema_name FROM information_schema.SCHEMATA ORDER BY schema_name`, mysqlSkipDB)
}

// terminalPgDatabases PostgreSQL 业务库。
func terminalPgDatabases(item *database.Database) ([]string, error) {
	info, err := terminalInstanceInfo(item)
	if err != nil {
		return nil, err
	}
	db, err := info.OpenSQL()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return queryTerminalNames(db,
		`SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname`, nil)
}

// terminalMongoDatabases MongoDB 业务库。
func terminalMongoDatabases(item *database.Database) ([]string, error) {
	info, err := terminalInstanceInfo(item)
	if err != nil {
		return nil, err
	}
	cli, err := info.OpenMongo()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	names, err := cli.ListDatabaseNames(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n = strings.TrimSpace(n); strings.Compare(n, ``) != 0 && !mongoSkipDB(n) {
			out = append(out, n)
		}
	}
	return out, nil
}

// queryTerminalNames 执行单列查询并按需过滤系统库。
func queryTerminalNames(db *sql.DB, query string, skip func(string) bool) ([]string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]string, 0)
	for rows.Next() {
		var name string
		if rows.Scan(&name) != nil {
			continue
		}
		name = strings.TrimSpace(name)
		if strings.Compare(name, ``) == 0 || (skip != nil && skip(strings.ToLower(name))) {
			continue
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// terminalRedisDatabases Redis 默认 16 个逻辑库编号（切换用 SELECT n）。
func terminalRedisDatabases() []string {
	out := make([]string, 0, 16)
	for i := 0; i < 16; i++ {
		out = append(out, strconv.Itoa(i))
	}
	return out
}
