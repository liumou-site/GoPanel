// RequestMysql.go MySQL/MariaDB 管理域的写操作请求体（入参）。
package database

// MysqlDBCreate 在 MySQL/MariaDB 实例上创建数据库。
type MysqlDBCreate struct {
	// Name 库名
	Name string `json:"name"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Format 字符集（utf8mb4 等）
	Format string `json:"format"`
	// Collation 排序规则
	Collation string `json:"collation"`
	// Username 同时创建的账号（可空）
	Username string `json:"username"`
	// Password 账号密码
	Password string `json:"password"`
	// Permission 账号可访问主机（%/localhost/逗号分隔）
	Permission string `json:"permission"`
	// Description 描述
	Description string `json:"description"`
}

// MysqlDBDelete 删除 MySQL/MariaDB 数据库。
type MysqlDBDelete struct {
	// Id 记录 ID
	Id uint `json:"id"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Name 库名
	Name string `json:"name"`
	// ForceDelete 强制删除（忽略关联检查）
	ForceDelete bool `json:"force_delete"`
}

// MysqlUserCreate 创建 MySQL 账号。
type MysqlUserCreate struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Username 用户名
	Username string `json:"username"`
	// Password 密码
	Password string `json:"password"`
	// Host 授权主机（%/localhost/IP）
	Host string `json:"host"`
	// Description 描述
	Description string `json:"description"`
	// Dbs 初始授权的库列表（可空）
	Dbs []string `json:"dbs"`
}

// MysqlUserUpdate 更新 MySQL 账号（改主机/描述）。
type MysqlUserUpdate struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Username 用户名
	Username string `json:"username"`
	// Host 当前主机
	Host string `json:"host"`
	// NewHost 新主机
	NewHost string `json:"new_host"`
	// Description 描述
	Description string `json:"description"`
}

// MysqlUserPassword 修改 MySQL 账号密码。
type MysqlUserPassword struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Username 用户名
	Username string `json:"username"`
	// Host 主机
	Host string `json:"host"`
	// Password 新密码
	Password string `json:"password"`
}

// MysqlUserDelete 删除 MySQL 账号。
type MysqlUserDelete struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Username 用户名
	Username string `json:"username"`
	// Host 主机
	Host string `json:"host"`
}

// MysqlGrantCreate 授权 MySQL 账号访问某库。
type MysqlGrantCreate struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Db 被授权的库名
	Db string `json:"db"`
	// Username 用户名
	Username string `json:"username"`
	// Host 主机
	Host string `json:"host"`
}

// MysqlGrantDelete 回收 MySQL 账号对某库的授权。
type MysqlGrantDelete struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Db 库名
	Db string `json:"db"`
	// Username 用户名
	Username string `json:"username"`
	// Host 主机
	Host string `json:"host"`
}

// MysqlVariablesUpdate 更新 MySQL 运行时参数。
type MysqlVariablesUpdate struct {
	// Database 所属实例名称
	Database string `json:"database"`
	// Variables 参数键值对列表
	Variables []MysqlVariableItem `json:"variables"`
}

// MysqlVariableItem 单条参数键值。
type MysqlVariableItem struct {
	// Param 参数名
	Param string `json:"param"`
	// Value 参数值
	Value string `json:"value"`
}
