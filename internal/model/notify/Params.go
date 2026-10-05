// Params.go 通知中心列表查询参数。
package notify

// QueryRequest 通知中心列表查询
type QueryRequest struct {
	Level string // 级别筛选：info / warn / error（空为全部）
	Read  string // 已读筛选：unread / read（空为全部）
	Page  int
	Size  int
}

// Normalize 规范化入参（默认分页 1/20，最大 100；非法筛选值回退全部）
func (q *QueryRequest) Normalize() {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = 20
	}
	if q.Size > 100 {
		q.Size = 100
	}
	if !ValidLevel(q.Level) {
		q.Level = ``
	}
	if q.Read != ReadFilterUnread && q.Read != ReadFilterRead {
		q.Read = ReadFilterAll
	}
}
