// Package notify 站内消息通知的数据模型。
//
// 消息由各业务域在事件发生时发布（新版本发现、升级包就绪 / 失败等），
// 统一落库（panel_notify_message）供通知中心长期纳管；HTTP 层供前端
// 轮询列表与未读数。数据库不可用时服务层回退内存缓冲，模型不变。
package notify

// 消息级别
const (
	LevelInfo  = `info`  // 常规事件（检查结果、任务完成）
	LevelWarn  = `warn`  // 需要留意（如升级包校验降级）
	LevelError = `error` // 失败（下载失败等）
)

// 已读筛选取值（通知中心列表 read 参数）
const (
	ReadFilterAll    = ``       // 全部
	ReadFilterUnread = `unread` // 仅未读
	ReadFilterRead   = `read`   // 仅已读
)

// Message 一条站内消息
type Message struct {
	// ID 自增序号（数据库分配；内存兜底模式下进程内自增）
	ID int64 `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	// Level 级别 info / warn / error
	Level string `gorm:"column:level;size:16;index" json:"level"`
	// Title 一行标题（如「发现新版本 v5.4.1」）
	Title string `gorm:"column:title;size:200" json:"title"`
	// Content 详情（可为空；如检查文案、错误信息）
	Content string `gorm:"column:content;type:text" json:"content"`
	// NodeUUID 关联节点的 UUID（空表示本机 / 全局事件，与节点无关）
	NodeUUID string `gorm:"column:node_uuid;size:64;index" json:"node_uuid"`
	// NodeName 发布时刻的节点展示名（快照：节点后续改名不回填历史消息）
	NodeName string `gorm:"column:node_name;size:200" json:"node_name"`
	// CreatedAt 发布时间（unix 秒）
	CreatedAt int64 `gorm:"column:created_at;index" json:"created_at"`
	// Read 是否已读
	Read bool `gorm:"column:read;index" json:"read"`
}

// TableName 表名
func (Message) TableName() string { return `panel_notify_message` }

// ValidLevel 校验级别筛选取值
func ValidLevel(v string) bool {
	switch v {
	case LevelInfo, LevelWarn, LevelError:
		return true
	}
	return false
}

// ListResponse GET /notify/messages 响应
type ListResponse struct {
	List   []Message `json:"list"`   // 按时间倒序（最新在前）
	Unread int       `json:"unread"` // 当前未读总数
	Total  int       `json:"total"`  // 当前筛选条件下的消息总数
	// MultiNode 是否处于多节点部署（本机之外还有受管节点）。
	// 前端据此决定是否显示节点标签：单机部署下所有消息都来自本机，标签是噪音。
	MultiNode bool `json:"multi_node"`
}

// UnreadResponse GET /notify/unread 响应
type UnreadResponse struct {
	Count int `json:"count"`
}

// ReadRequest POST /notify/read 请求（ID=0 表示全部标记已读）
type ReadRequest struct {
	ID int64 `json:"id"`
}

// ReadResponse POST /notify/read 响应
type ReadResponse struct {
	Marked int `json:"marked"` // 本次标记的条数
	Unread int `json:"unread"` // 剩余未读
}

// DeleteResponse DELETE /notify/:id 响应
type DeleteResponse struct {
	Deleted int `json:"deleted"` // 本次删除的条数
}
