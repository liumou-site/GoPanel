// Package notify 站内消息通知服务。
//
// 设计：进程内环形缓冲保存最近 maxMessages 条消息，重启即清空 —— 通知是
// 「运行期发生的事件提醒」，不承担审计职责（审计走日志）。
// 各业务域经 Svc.Publish 推送事件；HTTP 层供前端轮询列表 / 未读数 / 标记已读。
// 发布与读取均以互斥锁保护；消息量上限内操作都是 O(缓冲) 的小开销。
package notify

import (
	"sync"
	"time"

	notifydata "cnb.cool/liumou.site/GoPanel/internal/model/notify"
)

// maxMessages 消息缓冲上限（超出后丢弃最旧消息）
const maxMessages = 200

// Service 站内消息通知服务
type Service struct {
	mu       sync.Mutex
	nextID   int64
	messages []*notifydata.Message // 按发布顺序保存（旧 → 新）；展示时倒序
}

// Svc 通知服务单例（handler 与各业务域直接引用）
var Svc = NewService()

// NewService 创建服务
func NewService() *Service {
	return &Service{messages: []*notifydata.Message{}}
}

// normalizeLevel 级别归一化（未知级别回退 info）
func normalizeLevel(level string) string {
	switch level {
	case notifydata.LevelWarn, notifydata.LevelError:
		return level
	}
	return notifydata.LevelInfo
}

// Publish 发布一条消息（并发安全），返回写入后的消息（含 ID / CreatedAt）。
// level 为 info / warn / error，未知级别按 info 处理。
func (s *Service) Publish(level, title, content string) *notifydata.Message {
	msg := &notifydata.Message{
		Level:     normalizeLevel(level),
		Title:     title,
		Content:   content,
		CreatedAt: time.Now().Unix(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	msg.ID = s.nextID
	s.messages = append(s.messages, msg)
	if len(s.messages) > maxMessages {
		// 丢最旧（切片前移：缓冲仅 200 条，开销可忽略）
		s.messages = s.messages[len(s.messages)-maxMessages:]
	}
	return msg
}

// List 返回消息列表（since 之后发布的消息，倒序，limit<=0 时取缓冲内全部）
func (s *Service) List(sinceID int64, limit int) *notifydata.ListResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]notifydata.Message, 0, len(s.messages))
	unread := 0
	for i := len(s.messages) - 1; i >= 0; i-- {
		msg := s.messages[i]
		if msg.ID > sinceID {
			if limit <= 0 || len(out) < limit {
				out = append(out, *msg)
			}
		}
		if !msg.Read {
			unread++
		}
	}
	return &notifydata.ListResponse{List: out, Unread: unread, Total: len(s.messages)}
}

// UnreadCount 未读消息数
func (s *Service) UnreadCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, msg := range s.messages {
		if !msg.Read {
			count++
		}
	}
	return count
}

// MarkRead 标记已读：id>0 标记单条，id==0 标记全部。返回本次标记条数与剩余未读。
func (s *Service) MarkRead(id int64) *notifydata.ReadResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	marked := 0
	for _, msg := range s.messages {
		if msg.Read {
			continue
		}
		if id == 0 || msg.ID == id {
			msg.Read = true
			marked++
		}
	}
	return &notifydata.ReadResponse{Marked: marked, Unread: s.unreadLocked()}
}

// unreadLocked 未读数（调用方持锁）
func (s *Service) unreadLocked() int {
	count := 0
	for _, msg := range s.messages {
		if !msg.Read {
			count++
		}
	}
	return count
}
