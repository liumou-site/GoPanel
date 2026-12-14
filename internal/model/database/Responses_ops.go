// Responses_ops.go 数据库管理域的操作类响应体（出参）。
//
// 从 Responses.go 拆出的原因：gvt 单文件行数门禁（.go 上限 300 行），
// 这组模型均为「操作回执」语义（文件名 / 权限 / 开关 / 关闭数），
// 与读视图模型分开便于扩展写操作。
package database

// BackupFileNameResponse 数据库备份产物文件名响应。
type BackupFileNameResponse struct {
	FileName string `json:"file_name"` // 备份包文件名
}

// MongoPrivilegesResponse Mongo 用户权限定义响应。
type MongoPrivilegesResponse struct {
	Permission string `json:"permission"` // 权限定义 JSON
}

// RemoteAccessResponse MySQL 远程访问开关响应。
type RemoteAccessResponse struct {
	Enabled bool `json:"enabled"` // 是否允许远程访问
}

// TerminalCloseAllResponse 关闭全部终端会话响应。
type TerminalCloseAllResponse struct {
	Closed int `json:"closed"` // 关闭的会话数
}
