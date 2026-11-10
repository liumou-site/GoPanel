// Package database 数据库管理服务。
//
// 参考 1Panel agent/utils/{mysql,postgresql,redis} 与 app/service/database*.go
// 的功能设计：数据库实例（远程连接 / 本机容器）的库、账号、授权、状态、
// 参数与备份管理。密码一律经 internal/secret 加密落库，使用时解密。
package database

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib" // PG 标准驱动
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
			cfg.Addr = fmt.Sprintf(`%s:%d`, i.Address, port)
		}
		cfg.Timeout = util.DurationSeconds(i.Timeout)
		cfg.ReadTimeout = 30 * time.Second
		cfg.ParseTime = true
		if i.SSL {
			tlsCfg, err := buildTLS(i.RootCert, i.ClientCert, i.ClientKey, i.SkipVerify)
			if err != nil {
				return ``, err
			}
			if err := mysql.RegisterTLSConfig(`gopanel-db`, tlsCfg); err != nil {
				return ``, err
			}
			cfg.TLSConfig = `gopanel-db`
		} else {
			cfg.TLSConfig = `false`
		}
		return cfg.FormatDSN(), nil
	case `postgresql`:
		sslMode := `disable`
		if i.SSL {
			sslMode = `require`
			if i.SkipVerify {
				sslMode = `prefer`
			}
		}
		initDB := i.InitialDB
		if initDB == `` {
			initDB = `postgres`
		}
		connTimeout := i.Timeout
		if connTimeout == 0 {
			connTimeout = 30
		}
		return fmt.Sprintf(`host=%s port=%d user=%s password=%s dbname=%s sslmode=%s connect_timeout=%d`,
			i.Address, port, i.Username, i.Password, initDB, sslMode, connTimeout), nil
	default:
		return ``, fmt.Errorf(`不支持的数据库类型: %s`, i.Type)
	}
}

// buildTLS 从 PEM 构造 TLS 配置。
func buildTLS(rootCert, clientCert, clientKey string, skipVerify bool) (*tls.Config, error) {
	cfg := &tls.Config{InsecureSkipVerify: skipVerify} // #nosec G402 -- 面板显式开关，默认校验证书
	if rootCert != `` {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(rootCert)) {
			return nil, fmt.Errorf(`CA 证书解析失败`)
		}
		cfg.RootCAs = pool
	}
	if clientCert != `` && clientKey != `` {
		cert, err := tls.X509KeyPair([]byte(clientCert), []byte(clientKey))
		if err != nil {
			return nil, fmt.Errorf(`客户端证书解析失败: %w`, err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}

// OpenSQL 打开 SQL 连接（mysql/pg 远程模式）并 Ping 校验。
func (i DBInfo) OpenSQL() (*sql.DB, error) {
	dsn, err := i.DSN()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(`mysql`, dsn)
	if i.Type == `postgresql` {
		db, err = sql.Open(`pgx`, dsn)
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
	if initDB == `` {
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
	if i.Username != `` || i.Password != `` {
		opts.SetAuth(options.Credential{Username: i.Username, Password: i.Password, AuthSource: initDB})
	}
	if i.SSL {
		tlsCfg, err := buildTLS(i.RootCert, i.ClientCert, i.ClientKey, i.SkipVerify)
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
