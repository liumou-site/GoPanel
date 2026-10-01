// Params.go 数据库管理域的查询参数（分页 + 过滤）。
package database

// QueryRequest 数据库实例分页查询条件。
type QueryRequest struct {
	// Id 精确主键（内部查询用）
	Id uint `json:"id" form:"id"`
	// Page 页码（从 1 起）
	Page int `json:"page" form:"page"`
	// Size 每页条数
	Size int `json:"size" form:"size"`
	// Keyword 名称/地址模糊关键字
	Keyword string `json:"keyword" form:"keyword"`
	// Type 数据库类型过滤（空=全部）
	Type string `json:"type" form:"type"`
	// From 来源过滤（local/remote，空=全部）
	From string `json:"from" form:"from"`
	// Name 精确名称（内部查询用）
	Name string `json:"name" form:"name"`
}

// MysqlQueryRequest MySQL 数据库记录分页查询条件。
type MysqlQueryRequest struct {
	// Page 页码（从 1 起）
	Page int `json:"page" form:"page"`
	// Size 每页条数
	Size int `json:"size" form:"size"`
	// Keyword 库名模糊关键字
	Keyword string `json:"keyword" form:"keyword"`
	// Database 所属 MySQL 实例名称（必填）
	Database string `json:"database" form:"database"`
}

// UserQueryRequest 数据库账号查询条件。
type UserQueryRequest struct {
	// Type 数据库类型
	Type string `json:"type"`
	// Database 所属实例名称
	Database string `json:"database"`
	// Keyword 用户名/主机模糊关键字
	Keyword string `json:"keyword"`
}

// PgQueryRequest PostgreSQL 数据库记录分页查询条件。
type PgQueryRequest struct {
	// Page 页码（从 1 起）
	Page int `json:"page" form:"page"`
	// Size 每页条数
	Size int `json:"size" form:"size"`
	// Keyword 库名模糊关键字
	Keyword string `json:"keyword" form:"keyword"`
	// Database 所属 PostgreSQL 实例名称（必填）
	Database string `json:"database" form:"database"`
}

// MongoQueryRequest MongoDB 数据库记录分页查询条件。
type MongoQueryRequest struct {
	// Page 页码（从 1 起）
	Page int `json:"page" form:"page"`
	// Size 每页条数
	Size int `json:"size" form:"size"`
	// Keyword 库名模糊关键字
	Keyword string `json:"keyword" form:"keyword"`
	// Database 所属 MongoDB 实例名称（必填）
	Database string `json:"database" form:"database"`
}
