// query.go 命令审计与水印的查询参数。
package bastion

// 分页默认与上限（与面板其它列表口径一致）
const (
	PageDefaultSize = 20  // 默认每页条数
	PageMaxSize     = 200 // 每页条数上限
)

// CommandQuery 命令审计记录查询参数。
type CommandQuery struct {
	SessionId string `json:"session_id" form:"session_id"` // 会话号
	Username  string `json:"username" form:"username"`     // 操作者
	HostUuid  string `json:"host_uuid" form:"host_uuid"`   // 主机 UUID
	Keyword   string `json:"keyword" form:"keyword"`       // 命令关键字
	Blocked   *bool  `json:"blocked" form:"blocked"`       // 仅看拦截（nil 表示全部）
	From      uint   `json:"from" form:"from"`             // 起始时间（Unix 秒）
	To        uint   `json:"to" form:"to"`                 // 结束时间（Unix 秒）
	Page      int    `json:"page" form:"page"`             // 页码
	Size      int    `json:"size" form:"size"`             // 每页条数
}

// Normalize 规范化分页参数（越界回落默认值）。
func (q *CommandQuery) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size <= 0 || q.Size > PageMaxSize {
		q.Size = PageDefaultSize
	}
}

// Offset 计算偏移量。
func (q *CommandQuery) Offset() int {
	q.Normalize()
	return (q.Page - 1) * q.Size
}
