// Package database 数据库管理服务。
//
// 参考 1Panel agent/utils/{mysql,postgresql,redis} 与 app/service/database*.go
// 的功能设计：数据库实例（远程连接 / 本机容器）的库、账号、授权、状态、
// 参数与备份管理。密码一律经 internal/secret 加密落库，使用时解密。
package database

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib" // PG 标准驱动
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// DBInfo 数据库连接信息（远程模式）。
type DBInfo struct {
	Type       string // 数据库类型
	Address    string // 地址
	Port       uint   // 端口
	InitialDB  string // 初始库
	Username   string // 账号
	Password   string // 密码（明文）
	SSL        bool   // 启用 TLS
	RootCert   string // CA 证书 PEM
	ClientKey  string // 客户端私钥 PEM
	ClientCert string // 客户端证书 PEM
	SkipVerify bool   // 跳过证书校验
	Timeout    uint   // 超时（秒）
}

// DefaultPort 各类型默认端口。
func DefaultPort(dbType string) uint {
	switch dbType {
	case `postgresql`:
		return 5432
	case `redis`, `valkey`:
		return 6379
	case `mongodb`:
		return 27017
	default:
		return 3306
	}
}

// DSN 拼装远程连接 DSN（mysql/pg），带超时与 TLS 配置。
//
// 地址以 / 开头按 unix socket 连接：Debian 系 MariaDB 的 root@localhost
// 默认使用 unix_socket 认证插件（按对端进程凭据免密，仅 socket 通道生效，
// TCP 一律退回密码认证报 1698），面板以 root 运行时经 socket 可直接免密纳管；
// PostgreSQL 的 libpq 同样支持 host=socket目录。
func (i DBInfo) DSN() (string, error) {
	port := i.Port
	if port == 0 {
		port = DefaultPort(i.Type)
	}
	switch i.Type {
	case `mysql`, `mariadb`:
		cfg := mysql.NewConfig()
		cfg.User = i.Username
		cfg.Passwd = i.Password
		if strings.HasPrefix(i.Address, `/`) {
			cfg.Net = `unix`
			cfg.Addr = i.Address
		} else {
			cfg.Net = `tcp`
			// net.JoinHostPort 自动给 IPv6 字面量加方括号，避免拼出
			// 2001:db8::1:3306 这类无法解析的地址。
			cfg.Addr = net.JoinHostPort(i.Address, strconv.FormatUint(uint64(port), 10))
		}
		cfg.Timeout = util.DurationSeconds(i.Timeout)
		cfg.ReadTimeout = 30 * time.Second
		cfg.ParseTime = true
		if i.SSL {
			serverName := ``
			if !strings.HasPrefix(i.Address, `/`) {
				serverName = i.Address
			}
			tlsCfg, err := buildTLS(tlsParams{rootCert: i.RootCert, clientCert: i.ClientCert, clientKey: i.ClientKey, skipVerify: i.SkipVerify, serverName: serverName})
			if err != nil {
				return ``, err
			}
			// 注册名按证书配置内容取哈希，避免固定全局名在并发/多实例间互相覆盖。
			tlsKey := `gopanel-db-` + tlsConfigKey(tlsParams{rootCert: i.RootCert, clientCert: i.ClientCert, clientKey: i.ClientKey, skipVerify: i.SkipVerify, serverName: serverName})
			if err := mysql.RegisterTLSConfig(tlsKey, tlsCfg); err != nil {
				return ``, err
			}
			cfg.TLSConfig = tlsKey
		} else {
			cfg.TLSConfig = `false`
		}
		return cfg.FormatDSN(), nil
	case `postgresql`:
		// PostgreSQL 的 TLS 证书无法通过 libpq 关键字 DSN 注入；统一由
		// postgresConnConfig() 构造 pgx ConnConfig（见 OpenSQL），这里直接报错
		// 防止调用方绕过证书校验拿一个 sslmode=require 的「假安全」DSN。
		return ``, fmt.Errorf(`PostgreSQL 连接请使用 OpenSQL()（TLS 配置需注入 pgx ConnConfig）`)
	default:
		return ``, fmt.Errorf(`不支持的数据库类型: %s`, i.Type)
	}
}

// OpenSQL 打开 SQL 连接（mysql/pg 远程模式）并 Ping 校验。
func (i DBInfo) OpenSQL() (*sql.DB, error) {
	var (
		db  *sql.DB
		err error
	)
	if strings.Compare(i.Type, `postgresql`) == 0 {
		// PostgreSQL 走 pgx ConnConfig，显式携带 TLS 配置：libpq DSN 的
		// sslmode=require 在未提供 sslrootcert 时并不会校验证书，且无法把
		// 已上传的 CA/客户端证书注入连接。这里直接构造 ConnConfig，保证
		// 「启用 TLS 且未勾选跳过校验」时执行完整证书校验。
		cfg, cfgErr := i.postgresConnConfig()
		if cfgErr != nil {
			return nil, cfgErr
		}
		db, err = sql.Open(`pgx`, stdlib.RegisterConnConfig(cfg))
	} else {
		dsn, dsnErr := i.DSN()
		if dsnErr != nil {
			return nil, dsnErr
		}
		db, err = sql.Open(`mysql`, dsn)
	}
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// postgresConnConfig 构造 pgx 连接配置（TLS 语义与 MySQL/Mongo 对齐）。
func (i DBInfo) postgresConnConfig() (*pgx.ConnConfig, error) {
	port := i.Port
	if port == 0 {
		port = DefaultPort(i.Type)
	}
	initDB := i.InitialDB
	if strings.Compare(initDB, ``) == 0 {
		initDB = `postgres`
	}
	timeout := util.DurationSeconds(i.Timeout)
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	// 先解析一个空 DSN 取得 pgx 默认配置，再覆盖全部连接字段；清空
	// Fallbacks，避免环境变量 PG* 把连接悄悄切到其他主机。
	cfg, err := pgx.ParseConfig(`host=localhost`)
	if err != nil {
		return nil, err
	}
	cfg.Host = i.Address
	if port > 65535 {
		return nil, fmt.Errorf(`PostgreSQL 端口超出范围: %d`, port)
	}
	cfg.Port = uint16(port) // #nosec G115 -- 已校验 port 不超过 65535
	cfg.User = i.Username
	cfg.Password = i.Password
	cfg.Database = initDB
	cfg.ConnectTimeout = timeout
	cfg.Fallbacks = nil
	if i.SSL {
		tlsCfg, tlsErr := buildTLS(tlsParams{rootCert: i.RootCert, clientCert: i.ClientCert, clientKey: i.ClientKey, skipVerify: i.SkipVerify, serverName: i.Address})
		if tlsErr != nil {
			return nil, tlsErr
		}
		cfg.TLSConfig = tlsCfg
	} else {
		cfg.TLSConfig = nil
	}
	return cfg, nil
}

// OpenRedis 打开 Redis 连接并 Ping 校验。
func (i DBInfo) OpenRedis() (*redis.Client, error) {
	port := i.Port
	if port == 0 {
		port = DefaultPort(i.Type)
	}
	timeout := i.Timeout
	if timeout == 0 {
		timeout = 30
	}
	cli := redis.NewClient(&redis.Options{
		Addr:        fmt.Sprintf(`%s:%d`, i.Address, port),
		Password:    i.Password,
		DB:          0,
		DialTimeout: time.Duration(timeout) * time.Second,
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		_ = cli.Close()
		return nil, err
	}
	return cli, nil
}

// OpenMongo 打开 MongoDB 连接并 Ping 校验。
func (i DBInfo) OpenMongo() (*mongo.Client, error) {
	port := i.Port
	if port == 0 {
		port = DefaultPort(i.Type)
	}
	initDB := i.InitialDB
	if strings.Compare(initDB, ``) == 0 {
		initDB = `admin`
	}
	timeout := i.Timeout
	if timeout == 0 {
		timeout = 30
	}
	opts := options.Client().
		ApplyURI(fmt.Sprintf(`mongodb://%s:%d`, i.Address, port)).
		SetConnectTimeout(time.Duration(timeout) * time.Second).
		SetServerSelectionTimeout(time.Duration(timeout) * time.Second)
	// 免密部署（本地默认安装常无认证）不附加凭据
	if strings.Compare(i.Username, ``) != 0 || strings.Compare(i.Password, ``) != 0 {
		opts.SetAuth(options.Credential{Username: i.Username, Password: i.Password, AuthSource: initDB})
	}
	if i.SSL {
		tlsCfg, err := buildTLS(tlsParams{rootCert: i.RootCert, clientCert: i.ClientCert, clientKey: i.ClientKey, skipVerify: i.SkipVerify, serverName: i.Address})
		if err != nil {
			return nil, err
		}
		opts.SetTLSConfig(tlsCfg)
	}
	cli, err := mongo.Connect(opts)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	if err := cli.Ping(ctx, nil); err != nil {
		_ = cli.Disconnect(context.Background())
		return nil, err
	}
	return cli, nil
}

// execInContainer 在本机容器内执行命令并返回输出（Docker Engine API，不依赖 docker CLI）。
// 用于 local 模式数据库的 SQL/命令执行与备份。实现见 docker.go。
