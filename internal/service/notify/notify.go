// Package notify 站内消息通知服务。
//
// 设计：消息统一落库（panel_notify_message）供通知中心长期纳管；
// 数据库未初始化（如单测环境）时回退进程内存缓冲（上限 maxMessages 条，
// 超出丢最旧、重启即清空）。各业务域经 Svc.Publish 推送事件；HTTP 层供
// 前端轮询列表 / 未读数 / 标记已读，通知中心页经 Page / Delete 纳管历史消息。
package notify

import (
	"sync"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"

	notifyrepo "cnb.cool/liumou178/GoPanel/internal/repository/notify"
)

// maxMessages 内存兜底缓冲上限（超出后丢弃最旧消息）
const maxMessages = 200

// Service 站内消息通知服务
type Service struct {
	mu     sync.Mutex
	nextID int64
	memory []*notifydata.Message // 数据库不可用时的兜底缓冲（旧 → 新）

	// multiNode 多节点判定（本机之外是否存在受管节点），由装配层注入
	// （service/hostnode 反向依赖本包，不能直接引用，同 SetChildNodeChecker 模式）。
	// nil 视为单机部署。前端据此决定是否显示节点标签。
	multiNode func() bool
}

// Svc 通知服务单例（handler 与各业务域直接引用）
var Svc = NewService()

// NewService 创建服务
func NewService() *Service {
	return &Service{memory: []*notifydata.Message{}}
}

// SetMultiNodeChecker 注入多节点判定（server 装配时调用；nil 恢复单机语义）。
func (s *Service) SetMultiNodeChecker(f func() bool) { s.multiNode = f }

// isMultiNode 当前是否多节点部署（判定器缺失按单机处理）。
func (s *Service) isMultiNode() bool {
	return s.multiNode != nil && s.multiNode()
}

// normalizeLevel 级别归一化（未知级别回退 info）
func normalizeLevel(level string) string {
	switch level {
	case notifydata.LevelWarn, notifydata.LevelError:
		return level
	}
	return notifydata.LevelInfo
}

// Publish 发布一条与节点无关的常规消息（本机 / 全局事件；多节点部署下
// 前端显示为「本机」标签）。并发安全，返回写入后的消息（含 ID / CreatedAt）。
func (s *Service) Publish(level, title, content string) *notifydata.Message {
	return s.PublishNode(&notifydata.PublishNodeInput{
		Level: level, Title: title, Content: content,
	})
}

// PublishNode 发布一条与特定节点相关的消息（NodeUUID/NodeName 随消息落库，
// 前端在多节点部署下显示节点标签）。nodeName 取发布时刻的展示名快照。
func (s *Service) PublishNode(in *notifydata.PublishNodeInput) *notifydata.Message {
	if in == nil {
		return nil
	}
	return s.publish(&notifydata.Message{
		Level:     normalizeLevel(in.Level),
		Title:     in.Title,
		Content:   in.Content,
		NodeUUID:  in.NodeUUID,
		NodeName:  in.NodeName,
		CreatedAt: time.Now().Unix(),
	})
}

// publish 落库优先，数据库不可用时写入内存兜底缓冲。
func (s *Service) publish(msg *notifydata.Message) *notifydata.Message {
	if err := notifyrepo.New().Create(msg); err == nil {
		return msg
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	msg.ID = s.nextID
	s.memory = append(s.memory, msg)
	if len(s.memory) > maxMessages {
		// 丢最旧（切片前移：缓冲仅 200 条，开销可忽略）
		s.memory = s.memory[len(s.memory)-maxMessages:]
	}
	return msg
}

// List 返回消息列表（since 之后发布的消息，倒序，limit<=0 时取全部）。
// 兼容旧的增量拉取模型；数据库不可用时读内存兜底缓冲。
func (s *Service) List(sinceID int64, limit int) *notifydata.ListResponse {
	repo := notifyrepo.New()
	rows, err := repo.ListSince(sinceID, limit)
	if err == nil {
		unread, uerr := repo.CountUnread()
		total, terr := repo.CountAll()
		if uerr == nil && terr == nil {
			return &notifydata.ListResponse{
				List: toValues(rows), Unread: int(unread), Total: int(total),
				MultiNode: s.isMultiNode(),
			}
		}
	}
	return s.listMemory(sinceID, limit)
}

// Page 通知中心分页查询（级别 / 已读筛选），返回倒序分页列表、
// 未读总数与当前筛选总数。数据库未初始化时按内存兜底缓冲过滤。
func (s *Service) Page(query *notifydata.QueryRequest) (*notifydata.ListResponse, error) {
	query.Normalize()
	repo := notifyrepo.New()
	if !repo.Ready() {
		return s.pageMemory(query), nil
	}
	rows, total, err := repo.ListBy(query)
	if err != nil {
		return nil, err
	}
	unread, err := repo.CountUnread()
	if err != nil {
		return nil, err
	}
	return &notifydata.ListResponse{
		List: toValues(rows), Unread: int(unread), Total: int(total),
		MultiNode: s.isMultiNode(),
	}, nil
}

// UnreadCount 未读消息数（数据库不可用时统计内存兜底缓冲）
func (s *Service) UnreadCount() int {
	if count, err := notifyrepo.New().CountUnread(); err == nil {
		return int(count)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unreadLocked()
}

// MarkRead 标记已读：id>0 标记单条，id==0 标记全部。返回本次标记条数与剩余未读。
func (s *Service) MarkRead(id int64) (*notifydata.ReadResponse, error) {
	repo := notifyrepo.New()
	if !repo.Ready() {
		return s.markReadMemory(id), nil
	}
	marked, err := repo.MarkRead(id)
	if err != nil {
		return nil, err
	}
	unread, err := repo.CountUnread()
	if err != nil {
		return nil, err
	}
	return &notifydata.ReadResponse{Marked: int(marked), Unread: int(unread)}, nil
}

// Delete 删除单条消息（数据库不可用时删内存兜底缓冲）
func (s *Service) Delete(id int64) (*notifydata.DeleteResponse, error) {
	repo := notifyrepo.New()
	if !repo.Ready() {
		n, err := s.deleteMemory(id)
		if err != nil {
			return nil, err
		}
		return &notifydata.DeleteResponse{Deleted: n}, nil
	}
	n, err := repo.Delete(id)
	if err != nil {
		return nil, err
	}
	return &notifydata.DeleteResponse{Deleted: int(n)}, nil
}

// listMemory 内存兜底：since 过滤 + 倒序 + limit 截断
func (s *Service) listMemory(sinceID int64, limit int) *notifydata.ListResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]notifydata.Message, 0, len(s.memory))
	unread := 0
	for i := len(s.memory) - 1; i >= 0; i-- {
		msg := s.memory[i]
		if msg.ID > sinceID {
			if limit <= 0 || len(out) < limit {
				out = append(out, *msg)
			}
		}
		if !msg.Read {
			unread++
		}
	}
	return &notifydata.ListResponse{List: out, Unread: unread, Total: len(s.memory), MultiNode: s.isMultiNode()}
}

// pageMemory 内存兜底：级别 / 已读筛选 + 分页（倒序，最新在前）
func (s *Service) pageMemory(query *notifydata.QueryRequest) *notifydata.ListResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := make([]*notifydata.Message, 0, len(s.memory))
	unread := 0
	for i := len(s.memory) - 1; i >= 0; i-- {
		msg := s.memory[i]
		if !msg.Read {
			unread++
		}
		if !matchFilter(msg, query) {
			continue
		}
		filtered = append(filtered, msg)
	}
	start := (query.Page - 1) * query.Size
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + query.Size
	if end > len(filtered) {
		end = len(filtered)
	}
	out := make([]notifydata.Message, 0, end-start)
	for _, msg := range filtered[start:end] {
		out = append(out, *msg)
	}
	return &notifydata.ListResponse{List: out, Unread: unread, Total: len(filtered), MultiNode: s.isMultiNode()}
}

// markReadMemory 内存兜底：标记已读（重复标记不计数）
func (s *Service) markReadMemory(id int64) *notifydata.ReadResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	marked := 0
	for _, msg := range s.memory {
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

// deleteMemory 内存兜底：删除单条（不存在返回 ErrNotFound）
func (s *Service) deleteMemory(id int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, msg := range s.memory {
		if msg.ID == id {
			s.memory = append(s.memory[:i], s.memory[i+1:]...)
			return 1, nil
		}
	}
	return 0, berrors.ErrNotFound
}

// unreadLocked 未读数（调用方持锁）
func (s *Service) unreadLocked() int {
	count := 0
	for _, msg := range s.memory {
		if !msg.Read {
			count++
		}
	}
	return count
}

// matchFilter 内存兜底过滤条件（级别 / 已读）
func matchFilter(msg *notifydata.Message, query *notifydata.QueryRequest) bool {
	if query.Level != `` && msg.Level != query.Level {
		return false
	}
	switch query.Read {
	case notifydata.ReadFilterUnread:
		return !msg.Read
	case notifydata.ReadFilterRead:
		return msg.Read
	}
	return true
}

// toValues 指针切片转值切片
func toValues(rows []*notifydata.Message) []notifydata.Message {
	out := make([]notifydata.Message, 0, len(rows))
	for _, row := range rows {
		out = append(out, *row)
	}
	return out
}
