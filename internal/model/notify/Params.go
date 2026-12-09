// Params.go 通知中心列表查询参数。
package notify

import "strings"

// QueryRequest 通知中心列表查询
type QueryRequest struct {
	Level string // 级别筛选：info / warn / error（空为全部）
	Read  string // 已读筛选：unread / read（空为全部）
	Page  int
	Size  int
}

// PublishNodeInput 节点相关消息的发布入参（Service.PublishNode）。
//
// 与节点无关的常规消息仍走 Publish(level, title, content)；节点消息额外
// 携带节点标识，多节点部署下前端据此显示节点标签。
type PublishNodeInput struct {
	Level    string // 级别 info / warn / error（未知级别按 info 处理）
	NodeUUID string // 关联节点 UUID；接入申请等「节点诞生前」的事件为空
	NodeName string // 发布时刻的节点展示名快照（节点后续改名不回填历史消息）
	Title    string // 一行标题
	Content  string // 详情（可为空）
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
	if !strings.EqualFold(q.Read, ReadFilterUnread) && !strings.EqualFold(q.Read, ReadFilterRead) {
		q.Read = ReadFilterAll
	}
}
