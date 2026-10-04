// Params.go 数据库管理域的查询参数（分页 + 过滤）。
package database

// QueryRequest 数据库实例分页查询条件。
type QueryRequest struct {
	// Id 精确主键（内部查询用）
	Id uint `json:"id" form:"id"`
	// Uuid 精确全局标识（关联/外部查询用）
	Uuid string `json:"uuid" form:"uuid"`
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
	// InstanceUuid 所属实例UUID（必填）
	InstanceUuid string `json:"instance_uuid" form:"instance_uuid"`
}

// UserQueryRequest 数据库账号查询条件。
type UserQueryRequest struct {
	// Type 数据库类型
	Type string `json:"type"`
	// InstanceUuid 所属实例UUID
	InstanceUuid string `json:"instance_uuid"`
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
	// InstanceUuid 所属 PostgreSQL 实例UUID（必填）
	InstanceUuid string `json:"instance_uuid" form:"instance_uuid"`
}

// MongoQueryRequest MongoDB 数据库记录分页查询条件。
type MongoQueryRequest struct {
	// Page 页码（从 1 起）
	Page int `json:"page" form:"page"`
	// Size 每页条数
	Size int `json:"size" form:"size"`
	// Keyword 库名模糊关键字
	Keyword string `json:"keyword" form:"keyword"`
	// InstanceUuid 所属 MongoDB 实例UUID（必填）
	InstanceUuid string `json:"instance_uuid" form:"instance_uuid"`
}

// EnsureUserParams ensureUserRecord 幂等 upsert 账号记录所需的内部参数。
type EnsureUserParams struct {
	// Type 数据库类型
	Type string
	// InstanceUuid 所属实例UUID
	InstanceUuid string
	// Username 账号名
	Username string
	// Host 主机（PostgreSQL 无主机维度时固定 localhost）
	Host string
	// PasswordEnc 加密后的密码
	PasswordEnc string
	// Description 描述
	Description string
}
