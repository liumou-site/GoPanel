// terminal.go 数据库实例 Web 终端域的数据契约与落库实体。
//
// 把终端票据请求、在线会话视图、实例内库名与快捷命令 DTO 聚合在此，
// 避免撑大既有的 Request.go / Responses.go。
package database

// DBTerminalTicketRequest 签发终端票据的可选入参。
type DBTerminalTicketRequest struct {
	// SessionID 重连时附着到既有会话；空表示新建会话。
	SessionID string `json:"session_id"`
}

// DBTerminalSessionView 在线终端会话视图（不回传任何凭据）。
type DBTerminalSessionView struct {
	SessionID    string `json:"session_id"`    // 会话唯一编号
	InstanceUuid string `json:"instance_uuid"` // 所属实例 UUID
	Name         string `json:"name"`          // 实例名称
	Type         string `json:"type"`          // 归一化数据库类型
	From         string `json:"from"`          // 实例来源
	Cli          string `json:"cli"`           // 自动登录使用的客户端
	StartedAt    int64  `json:"started_at"`    // 会话建立时间（Unix 秒）
	LastSeen     int64  `json:"last_seen"`     // 最近活动时间（Unix 秒）
	Attached     bool   `json:"attached"`      // 当前是否有浏览器连接
}

// DBTerminalDatabasesView 实例内真实库名列表（供终端切换库下拉）。
type DBTerminalDatabasesView struct {
	Databases []string `json:"databases"` // 库名（Redis 为 0..N 的库编号）
}

// DBQuickCommand 快捷命令（落库实体，Uuid 由 store 全局回调填 UUIDv7）。
type DBQuickCommand struct {
	Id      uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`
	Uuid    string `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`
	Name    string `gorm:"column:name;size:100" json:"name" xml:"name"`
	Command string `gorm:"column:command;size:2000" json:"command" xml:"command"`
	DBType  string `gorm:"column:db_type;size:30;index" json:"db_type" xml:"db_type"`
	Sort    int    `gorm:"column:sort" json:"sort" xml:"sort"`
	Builtin bool   `gorm:"column:builtin" json:"builtin" xml:"builtin"`
	Created uint   `gorm:"column:created" json:"created" xml:"created"`
	Updated uint   `gorm:"column:updated" json:"updated" xml:"updated"`
}

// TableName 表名。
func (DBQuickCommand) TableName() string { return `db_terminal_command` }

// DBQuickCommandQuery 快捷命令查询条件（空=全部）。
type DBQuickCommandQuery struct {
	DBType string `json:"db_type"`
}

// DBQuickCommandCreate 新增自定义快捷命令。
type DBQuickCommandCreate struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	DBType  string `json:"db_type"`
	Sort    int    `json:"sort"`
}

// DBQuickCommandUpdate 修改自定义快捷命令（空字段沿用原值）。
type DBQuickCommandUpdate struct {
	Uuid    string `json:"uuid"`
	Name    string `json:"name"`
	Command string `json:"command"`
	DBType  string `json:"db_type"`
	Sort    *int   `json:"sort"`
}

// DBQuickCommandView 快捷命令视图。
type DBQuickCommandView struct {
	Uuid    string `json:"uuid"`
	Name    string `json:"name"`
	Command string `json:"command"`
	DBType  string `json:"db_type"`
	Sort    int    `json:"sort"`
	Builtin bool   `json:"builtin"`
	Created uint   `json:"created"`
}
