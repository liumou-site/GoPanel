// Package notify 站内消息通知的数据模型。
//
// 消息由各业务域在事件发生时发布（新版本发现、升级包就绪 / 失败等），
// 进程内存保存最近若干条，HTTP 层供前端轮询列表与未读数。
package notify

// 消息级别
const (
	LevelInfo  = `info`  // 常规事件（检查结果、任务完成）
	LevelWarn  = `warn`  // 需要留意（如升级包校验降级）
	LevelError = `error` // 失败（下载失败等）
)

// Message 一条站内消息
type Message struct {
	// ID 进程内自增序号（重启后从 1 重新计数；前端以 since 增量拉取）
	ID int64 `json:"id"`
	// Level 级别 info / warn / error
	Level string `json:"level"`
	// Title 一行标题（如「发现新版本 v5.4.1」）
	Title string `json:"title"`
	// Content 详情（可为空；如检查文案、错误信息）
	Content string `json:"content"`
	// CreatedAt 发布时间（unix 秒）
	CreatedAt int64 `json:"created_at"`
	// Read 是否已读
	Read bool `json:"read"`
}

// ListResponse GET /notify/messages 响应
type ListResponse struct {
	List   []Message `json:"list"`   // 按时间倒序（最新在前）
	Unread int       `json:"unread"` // 当前未读总数
	Total  int       `json:"total"`  // 缓冲内的消息总数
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
