// Request.go 数据库管理域的写操作请求体（入参）：实例与备份部分。
package database

// DatabaseCreate 新增数据库实例（连接配置）。
type DatabaseCreate struct {
	// Name 实例名称（唯一）
	Name string `json:"name"`
	// Type 数据库类型（mysql/mariadb/postgresql/redis/valkey/mongodb；字段要求随类型变化）
	Type string `json:"type"`
	// From 来源（local=本机容器 remote=远程）
	From string `json:"from"`
	// Version 版本（展示用，可为空）
	Version string `json:"version"`
	// Address 地址（远程 IP/域名，local 时填容器名）
	Address string `json:"address"`
	// Engine 容器所属引擎（local 来源；不填时后端按容器名自动探测）
	Engine string `json:"engine"`
	// EngineOwner 容器引擎所属宿主用户
	EngineOwner string `json:"engine_owner"`
	// EngineEndpoint 容器引擎端点（local 来源；用于同名容器精确路由，后端会校验）
	EngineEndpoint string `json:"engine_endpoint"`
	// Port 端口
	Port uint `json:"port"`
	// InitialDB 初始库（PG 默认 postgres，MongoDB 默认 admin；Redis/Valkey 无需填写）
	InitialDB string `json:"initial_db"`
	// Username 管理账号（SQL/MongoDB 必填，Redis/Valkey 无账号概念可留空）
	Username string `json:"username"`
	// Password 管理密码（远程 SQL/MongoDB 必填；Redis/Valkey 免密部署可留空）
	Password string `json:"password"`
	// SSL 启用 TLS
	SSL bool `json:"ssl"`
	// RootCert CA 证书 PEM
	RootCert string `json:"root_cert"`
	// ClientKey 客户端私钥 PEM
	ClientKey string `json:"client_key"`
	// ClientCert 客户端证书 PEM
	ClientCert string `json:"client_cert"`
	// SkipVerify 跳过证书校验
	SkipVerify bool `json:"skip_verify"`
	// Timeout 连接超时（秒）
	Timeout uint `json:"timeout"`
	// Description 描述
	Description string `json:"description"`
	// ServiceUnit 绑定的宿主机 systemd unit（host 来源时填写，如 mariadb.service）
	ServiceUnit string `json:"service_unit"`
}

// DatabaseUpdate 编辑数据库实例（密码留空沿用原值）。
type DatabaseUpdate struct {
	// Uuid 实例 UUID
	Uuid string `json:"uuid"`
	// Type 数据库类型
	Type string `json:"type"`
	// Version 版本
	Version string `json:"version"`
	// Address 地址
	Address string `json:"address"`
	// Engine 容器所属引擎（local 来源；不填时按容器名重新探测）
	Engine string `json:"engine"`
	// EngineOwner 容器引擎所属宿主用户
	EngineOwner string `json:"engine_owner"`
	// EngineEndpoint 容器引擎端点（local 来源；用于同名容器精确路由）
	EngineEndpoint string `json:"engine_endpoint"`
	// Port 端口
	Port uint `json:"port"`
	// InitialDB 初始库
	InitialDB string `json:"initial_db"`
	// Username 管理账号
	Username string `json:"username"`
	// Password 管理密码（留空沿用原值）
	Password string `json:"password"`
	// SSL 启用 TLS
	SSL bool `json:"ssl"`
	// RootCert CA 证书 PEM（留空沿用原值）
	RootCert string `json:"root_cert"`
	// ClientKey 客户端私钥 PEM（留空沿用原值）
	ClientKey string `json:"client_key"`
	// ClientCert 客户端证书 PEM（留空沿用原值）
	ClientCert string `json:"client_cert"`
	// SkipVerify 跳过证书校验
	SkipVerify bool `json:"skip_verify"`
	// Timeout 连接超时（秒）
	Timeout uint `json:"timeout"`
	// Description 描述
	Description string `json:"description"`
	// ServiceUnit 绑定的宿主机 systemd unit（host 来源时使用）
	ServiceUnit string `json:"service_unit"`
}

// DatabaseDelete 删除数据库实例。
type DatabaseDelete struct {
	// Uuid 实例 UUID
	Uuid string `json:"uuid"`
	// ForceDelete 强制删除（忽略关联检查）
	ForceDelete bool `json:"force_delete"`
}

// DBCheck 数据库连接测试。
type DBCheck struct {
	// Type 数据库类型
	Type string `json:"type"`
	// Address 地址
	Address string `json:"address"`
	// Port 端口
	Port uint `json:"port"`
	// InitialDB 初始库（Redis/Valkey 无需填写）
	InitialDB string `json:"initial_db"`
	// Username 管理账号（Redis/Valkey 无账号概念可留空）
	Username string `json:"username"`
	// Password 管理密码
	Password string `json:"password"`
	// SSL 启用 TLS
	SSL bool `json:"ssl"`
	// RootCert CA 证书 PEM
	RootCert string `json:"root_cert"`
	// ClientKey 客户端私钥 PEM
	ClientKey string `json:"client_key"`
	// ClientCert 客户端证书 PEM
	ClientCert string `json:"client_cert"`
	// SkipVerify 跳过证书校验
	SkipVerify bool `json:"skip_verify"`
	// Timeout 连接超时（秒）
	Timeout uint `json:"timeout"`
}

// BackupCreate 执行数据库备份。
type BackupCreate struct {
	// InstanceUuid 所属实例UUID
	InstanceUuid string `json:"instance_uuid"`
	// Name 库名（PG/MySQL 需要；Redis/MongoDB 可空=整实例）
	Name string `json:"name"`
}

// BackupRecover 从备份文件恢复。
type BackupRecover struct {
	// InstanceUuid 所属实例UUID
	InstanceUuid string `json:"instance_uuid"`
	// Name 库名
	Name string `json:"name"`
	// FileName 备份文件名（不含路径）
	FileName string `json:"file_name"`
}

// ContainerDetect 本机容器探测请求。
type ContainerDetect struct {
	// Type 数据库类型
	Type string `json:"type"`
}

// HostServiceAction 宿主机服务操作请求（数据库实例绑定的 systemd unit）。
type HostServiceAction struct {
	// Action 操作（start/stop/restart/reload/enable/disable）
	Action string `json:"action"`
}

// HostAdopt 一键纳管宿主机数据库服务（native systemd 安装或容器运行均可）。
type HostAdopt struct {
	// Service 服务清单名（mysql/mariadb/postgresql/redis/valkey/mongodb）
	Service string `json:"service"`
	// Name 实例名称（空则取服务名）
	Name string `json:"name"`
	// Port 连接端口（空则自动探测/取默认端口）
	Port uint `json:"port"`
	// Username 管理账号（mysql/mariadb 缺省 root，postgresql 缺省 postgres，redis 缺省 default）
	Username string `json:"username"`
	// Password 管理密码（本机免密服务可留空）
	Password string `json:"password"`
	// InitialDB 初始库（PostgreSQL 缺省 postgres）
	InitialDB string `json:"initial_db"`
	// Description 描述
	Description string `json:"description"`
}
