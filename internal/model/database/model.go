// model.go 数据库管理域的落库实体、类型枚举与领域方法。
//
// 参考 1Panel agent/app/model/database*.go 的功能设计，按 GoPanel 实体规范
// （Id 主键 + Created/Updated Unix 秒时间戳 + 显式 gorm tag）落地：
//
//	Database          数据库实例（连接配置，local=本机容器 / remote=远程地址）
//	DatabaseUser      数据库账号（在具体实例上创建的账号 + 主机绑定）
//	DatabaseGrant     账号对某库的授权记录
//	DatabaseMysql     MySQL/MariaDB 实例内的数据库记录
//	DatabasePostgresql PostgreSQL 实例内的数据库记录
//	DatabaseMongodb   MongoDB 实例内的数据库记录
//
// 安全约定：密码字段一律经 internal/secret AES-GCM 加密落库，
// 列表/详情接口不回传明文（密码仅用于后端建连与校验）。
package database

import "strings"

// 数据库类型（与前端下拉、路由参数保持一致）。
const (
	// TypeMySQL MySQL
	TypeMySQL = `mysql`
	// TypeMariaDB MariaDB
	TypeMariaDB = `mariadb`
	// TypePostgresql PostgreSQL
	TypePostgresql = `postgresql`
	// TypeRedis Redis
	TypeRedis = `redis`
	// TypeValkey Valkey（与 Redis 协议兼容，连接字段同缓存类）
	TypeValkey = `valkey`
	// TypeMongodb MongoDB
	TypeMongodb = `mongodb`
)

// 实例来源。
const (
	// FromLocal 本机容器（本机 Docker 中运行的数据库容器）
	FromLocal = `local`
	// FromHost 宿主机直接安装（systemd 托管，经本机 TCP 连接管理）
	FromHost = `host`
	// FromRemote 远程连接
	FromRemote = `remote`
)

// ValidFrom 校验实例来源取值。
func ValidFrom(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case FromLocal, FromHost, FromRemote, ``:
		return true
	default:
		return false
	}
}

// ValidType 校验数据库类型取值。
func ValidType(v string) bool {
	switch strings.ToLower(v) {
	case TypeMySQL, TypeMariaDB, TypePostgresql, TypeRedis, TypeValkey, TypeMongodb:
		return true
	default:
		return false
	}
}

// NormalizeType 归一化数据库类型（mariadb 归 mysql 分组、valkey 与 Redis
// 协议兼容归 redis 分组，未知值缺省回退 mysql）。
func NormalizeType(v string) string {
	switch strings.ToLower(v) {
	case TypeMariaDB:
		return TypeMySQL
	case TypeValkey:
		return TypeRedis
	case TypePostgresql:
		return TypePostgresql
	case TypeRedis:
		return TypeRedis
	case TypeMongodb:
		return TypeMongodb
	default:
		return TypeMySQL
	}
}

// Database 数据库实例（连接配置）。
type Database struct {
	Id             uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                             // 主键ID
	Uuid           string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`              // 全局标识（UUIDv7）
	Name           string `gorm:"column:name;size:100;uniqueIndex" json:"name" xml:"name"`             // 实例名称（唯一）
	Type           string `gorm:"column:type;size:30" json:"type" xml:"type"`                          // 数据库类型（mysql/mariadb/postgresql/redis/valkey/mongodb）
	From           string `gorm:"column:from;size:10" json:"from" xml:"from"`                          // 来源（local=本机容器 host=宿主机安装 remote=远程）
	Version        string `gorm:"column:version;size:30" json:"version" xml:"version"`                 // 版本（远程连接时展示用，可为空）
	Address        string `gorm:"column:address;size:255" json:"address" xml:"address"`                // 地址（远程 IP/域名，或 local 时容器名；host 通常为 127.0.0.1，免密 MariaDB/MySQL 纳管时会自动改为本机 unix socket 路径；以 / 开头按 unix socket 连接）
	Engine         string `gorm:"column:engine;size:20" json:"engine" xml:"engine"`                    // 容器所属引擎（local 来源；docker/kiri/podman/nerdctl/lxc）
	EngineOwner    string `gorm:"column:engine_owner;size:64" json:"engine_owner" xml:"engine_owner"`  // 容器引擎所属宿主用户
	EngineEndpoint string `gorm:"column:engine_endpoint;size:255" json:"-" xml:"-"`                    // 容器引擎端点（local 来源；仅内部路由，不对外返回）
	Port           uint   `gorm:"column:port" json:"port" xml:"port"`                                  // 端口
	InitialDB      string `gorm:"column:initial_db;size:100" json:"initial_db" xml:"initial_db"`       // 初始库（PG 的 postgres / MongoDB 的 admin）
	Username       string `gorm:"column:username;size:100" json:"username" xml:"username"`             // 管理账号
	Password       string `gorm:"column:password;size:1024" json:"-" xml:"-"`                          // 管理密码（密文）
	ServiceUnit    string `gorm:"column:service_unit;size:100" json:"service_unit" xml:"service_unit"` // 绑定的宿主机 systemd unit（host 来源；如 mariadb.service）
	SSL            bool   `gorm:"column:ssl" json:"ssl" xml:"ssl"`                                     // 是否启用 TLS
	RootCert       string `gorm:"column:root_cert;type:text" json:"-" xml:"-"`                         // CA 证书 PEM（密文）
	ClientKey      string `gorm:"column:client_key;type:text" json:"-" xml:"-"`                        // 客户端私钥 PEM（密文）
	ClientCert     string `gorm:"column:client_cert;type:text" json:"-" xml:"-"`                       // 客户端证书 PEM（密文）
	SkipVerify     bool   `gorm:"column:skip_verify" json:"skip_verify" xml:"skip_verify"`             // 跳过证书校验
	Timeout        uint   `gorm:"column:timeout;default:30" json:"timeout" xml:"timeout"`              // 连接超时（秒）
	Description    string `gorm:"column:description;size:500" json:"description" xml:"description"`    // 描述
	Created        uint   `gorm:"column:created" json:"created" xml:"created"`                         // 创建时间（Unix 秒）
	Updated        uint   `gorm:"column:updated" json:"updated" xml:"updated"`                         // 更新时间（Unix 秒）
}

// TableName 表名
func (Database) TableName() string { return `db_database` }

// ApplyDefaults 新建实例时的默认值规范化
func (m *Database) ApplyDefaults() {
	m.Name = strings.TrimSpace(m.Name)
	m.Address = strings.TrimSpace(m.Address)
	m.Type = strings.ToLower(strings.TrimSpace(m.Type))
	m.From = strings.ToLower(strings.TrimSpace(m.From))
	m.ServiceUnit = strings.TrimSpace(m.ServiceUnit)
	m.Engine = strings.ToLower(strings.TrimSpace(m.Engine))
	m.EngineOwner = strings.TrimSpace(m.EngineOwner)
	m.EngineEndpoint = strings.TrimSpace(m.EngineEndpoint)
	if !strings.EqualFold(m.From, FromLocal) {
		// 引擎信息只对本机容器实例有意义；来源改成远程/宿主机后必须清空，
		// 避免旧端点残留导致后续误路由。
		m.Engine, m.EngineOwner, m.EngineEndpoint = ``, ``, ``
	}
	switch m.From {
	case FromHost:
		// 宿主机安装：默认经本机回环地址连接；若该地址 TCP 免密失败，
		// 纳管流程会自动改为探测到的本机 unix socket 路径（以 / 开头）。
		if strings.Compare(m.Address, ``) == 0 {
			m.Address = `127.0.0.1`
		}
	case ``:
		m.From = FromRemote
	}
	if m.Timeout == 0 {
		m.Timeout = 30
	}
	if strings.Compare(m.InitialDB, ``) == 0 {
		switch m.Type {
		case TypePostgresql:
			m.InitialDB = `postgres`
		case TypeMongodb:
			m.InitialDB = `admin`
		}
	}
}

// DatabaseUser 数据库账号（实例 + 库 + 用户名 + 主机 四元唯一）。
type DatabaseUser struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                      // 主键ID
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                                       // 全局标识（UUIDv7）
	Type         string `gorm:"column:type;size:30;uniqueIndex:uk_db_user" json:"type" xml:"type"`                            // 数据库类型
	InstanceUuid string `gorm:"column:instance_uuid;size:36;uniqueIndex:uk_db_user" json:"instance_uuid" xml:"instance_uuid"` // 所属实例UUID
	Username     string `gorm:"column:username;size:100;uniqueIndex:uk_db_user" json:"username" xml:"username"`               // 用户名
	Host         string `gorm:"column:host;size:100;uniqueIndex:uk_db_user" json:"host" xml:"host"`                           // 主机（MySQL 为授权主机 %/localhost/IP；PG/Redis/MongoDB 固定 localhost）
	Password     string `gorm:"column:password;size:1024" json:"-" xml:"-"`                                                   // 密码（密文）
	Description  string `gorm:"column:description;size:500" json:"description" xml:"description"`                             // 描述
	IsDelete     bool   `gorm:"column:is_delete" json:"is_delete" xml:"is_delete"`                                            // 已删除标记（保留元数据痕迹）
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                                                  // 创建时间（Unix 秒）
	Updated      uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                                  // 更新时间（Unix 秒）
}

// TableName 表名
func (DatabaseUser) TableName() string { return `db_database_user` }

// DatabaseGrant 账号授权记录（MySQL 场景：某库对某用户授权）。
type DatabaseGrant struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                                       // 主键ID
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                                        // 全局标识（UUIDv7）
	Type         string `gorm:"column:type;size:30;uniqueIndex:uk_db_grant" json:"type" xml:"type"`                            // 数据库类型
	InstanceUuid string `gorm:"column:instance_uuid;size:36;uniqueIndex:uk_db_grant" json:"instance_uuid" xml:"instance_uuid"` // 所属实例UUID
	DBName       string `gorm:"column:db_name;size:100;uniqueIndex:uk_db_grant" json:"db_name" xml:"db_name"`                  // 被授权的库名
	UserUuid     string `gorm:"column:user_uuid;size:36;uniqueIndex:uk_db_grant" json:"user_uuid" xml:"user_uuid"`             // 被授权账号UUID
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                                                   // 创建时间（Unix 秒）
	Updated      uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                                   // 更新时间（Unix 秒）
}

// TableName 表名
func (DatabaseGrant) TableName() string { return `db_database_grant` }

// DatabaseMysql MySQL/MariaDB 实例内的数据库记录。
type DatabaseMysql struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                     // 主键ID
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                      // 全局标识（UUIDv7）
	Name         string `gorm:"column:name;size:100" json:"name" xml:"name"`                                 // 库名
	From         string `gorm:"column:from;size:10" json:"from" xml:"from"`                                  // 来源（local/remote）
	InstanceUuid string `gorm:"column:instance_uuid;size:36;index" json:"instance_uuid" xml:"instance_uuid"` // 所属实例UUID
	Format       string `gorm:"column:format;size:50" json:"format" xml:"format"`                            // 字符集（utf8mb4 等）
	Collation    string `gorm:"column:collation;size:50" json:"collation" xml:"collation"`                   // 排序规则
	UserUuid     string `gorm:"column:user_uuid;size:36;index" json:"user_uuid" xml:"user_uuid"`             // 绑定账号UUID
	Password     string `gorm:"column:password;size:1024" json:"-" xml:"-"`                                  // 绑定账号密码（密文）
	Permission   string `gorm:"column:permission;size:100" json:"permission" xml:"permission"`               // 可访问主机（% / localhost / 逗号分隔）
	IsDelete     bool   `gorm:"column:is_delete" json:"is_delete" xml:"is_delete"`                           // 已删除标记
	Description  string `gorm:"column:description;size:500" json:"description" xml:"description"`            // 描述
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                                 // 创建时间（Unix 秒）
	Updated      uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                 // 更新时间（Unix 秒）
}

// TableName 表名
func (DatabaseMysql) TableName() string { return `db_database_mysql` }

// DatabasePostgresql PostgreSQL 实例内的数据库记录。
type DatabasePostgresql struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                     // 主键ID
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                      // 全局标识（UUIDv7）
	Name         string `gorm:"column:name;size:100" json:"name" xml:"name"`                                 // 库名
	From         string `gorm:"column:from;size:10" json:"from" xml:"from"`                                  // 来源（local/remote）
	InstanceUuid string `gorm:"column:instance_uuid;size:36;index" json:"instance_uuid" xml:"instance_uuid"` // 所属实例UUID
	Format       string `gorm:"column:format;size:50" json:"format" xml:"format"`                            // 模板/编码（utf8 等）
	UserUuid     string `gorm:"column:user_uuid;size:36;index" json:"user_uuid" xml:"user_uuid"`             // 绑定账号UUID
	Password     string `gorm:"column:password;size:1024" json:"-" xml:"-"`                                  // 绑定账号密码（密文）
	SuperUser    bool   `gorm:"column:super_user" json:"super_user" xml:"super_user"`                        // 是否超级用户
	IsDelete     bool   `gorm:"column:is_delete" json:"is_delete" xml:"is_delete"`                           // 已删除标记
	Description  string `gorm:"column:description;size:500" json:"description" xml:"description"`            // 描述
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                                 // 创建时间（Unix 秒）
	Updated      uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                 // 更新时间（Unix 秒）
}

// TableName 表名
func (DatabasePostgresql) TableName() string { return `db_database_postgresql` }

// DatabaseMongodb MongoDB 实例内的数据库记录。
type DatabaseMongodb struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                     // 主键ID
	Uuid         string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                      // 全局标识（UUIDv7）
	Name         string `gorm:"column:name;size:100" json:"name" xml:"name"`                                 // 库名
	From         string `gorm:"column:from;size:10" json:"from" xml:"from"`                                  // 来源（local/remote）
	InstanceUuid string `gorm:"column:instance_uuid;size:36;index" json:"instance_uuid" xml:"instance_uuid"` // 所属实例UUID
	UserUuid     string `gorm:"column:user_uuid;size:36;index" json:"user_uuid" xml:"user_uuid"`             // 绑定账号UUID
	Password     string `gorm:"column:password;size:1024" json:"-" xml:"-"`                                  // 绑定账号密码（密文）
	IsDelete     bool   `gorm:"column:is_delete" json:"is_delete" xml:"is_delete"`                           // 已删除标记
	Description  string `gorm:"column:description;size:500" json:"description" xml:"description"`            // 描述
	Created      uint   `gorm:"column:created" json:"created" xml:"created"`                                 // 创建时间（Unix 秒）
	Updated      uint   `gorm:"column:updated" json:"updated" xml:"updated"`                                 // 更新时间（Unix 秒）
}

// TableName 表名
func (DatabaseMongodb) TableName() string { return `db_database_mongodb` }
