// RequestNosql.go PostgreSQL/Redis/MongoDB 管理域的写操作请求体（入参）。
package database

// PostgresqlDBCreate 在 PostgreSQL 实例上创建数据库。
type PostgresqlDBCreate struct {
	// Name 库名
	Name string `json:"name"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Format 编码（UTF8 等）
	Format string `json:"format"`
	// Username 同时创建的账号（可空）
	Username string `json:"username"`
	// Password 账号密码
	Password string `json:"password"`
	// SuperUser 账号是否超级用户
	SuperUser bool `json:"super_user"`
	// Description 描述
	Description string `json:"description"`
}

// PostgresqlDBDelete 删除 PostgreSQL 数据库。
type PostgresqlDBDelete struct {
	// Id 记录 ID
	Id uint `json:"id"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// ForceDelete 强制删除
	ForceDelete bool `json:"force_delete"`
}

// PostgresqlPrivileges 变更 PostgreSQL 账号权限。
type PostgresqlPrivileges struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// Username 用户名
	Username string `json:"username"`
	// SuperUser 是否超级用户
	SuperUser bool `json:"super_user"`
	// Description 描述
	Description string `json:"description"`
}

// ChangeDBPassword 修改数据库管理账号密码（实例级）。
type ChangeDBPassword struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Value 新密码
	Value string `json:"value"`
}

// RedisConfUpdate 更新 Redis 运行配置。
type RedisConfUpdate struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Timeout 连接超时（秒）
	Timeout string `json:"timeout"`
	// Maxclients 最大客户端连接数
	Maxclients string `json:"maxclients"`
	// Maxmemory 最大内存
	Maxmemory string `json:"maxmemory"`
}

// RedisPersistenceUpdate 更新 Redis 持久化配置。
type RedisPersistenceUpdate struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Type 持久化类型（aof/rdb）
	Type string `json:"type"`
	// Appendonly 是否开启 AOF（yes/no）
	Appendonly string `json:"appendonly"`
	// Appendfsync AOF 同步策略（always/everysec/no）
	Appendfsync string `json:"appendfsync"`
	// Save RDB 快照规则（如 "900 1 300 10"）
	Save string `json:"save"`
}

// MongodbDBCreate 在 MongoDB 实例上创建数据库（绑定账号）。
type MongodbDBCreate struct {
	// Name 库名
	Name string `json:"name"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Username 绑定的账号
	Username string `json:"username"`
	// Password 账号密码
	Password string `json:"password"`
	// Permission 权限（dbOwner/read/readWrite/userAdmin）
	Permission string `json:"permission"`
	// Description 描述
	Description string `json:"description"`
}

// MongodbDBDelete 删除 MongoDB 数据库。
type MongodbDBDelete struct {
	// Id 记录 ID
	Id uint `json:"id"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// ForceDelete 强制删除
	ForceDelete bool `json:"force_delete"`
}

// MongodbBind 绑定 MongoDB 账号到库。
type MongodbBind struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// Username 用户名
	Username string `json:"username"`
	// Password 密码
	Password string `json:"password"`
}

// MongodbPassword 修改 MongoDB 账号密码。
type MongodbPassword struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// Username 用户名
	Username string `json:"username"`
	// Password 新密码
	Password string `json:"password"`
}

// MongodbPrivileges 变更 MongoDB 账号权限。
type MongodbPrivileges struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// Username 用户名
	Username string `json:"username"`
	// Permission 权限（dbOwner/read/readWrite/userAdmin）
	Permission string `json:"permission"`
}
