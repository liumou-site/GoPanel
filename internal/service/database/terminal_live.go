// terminal_live.go 长驻数据库终端会话：PTY 与 WS 生命周期解耦。
//
// 一个会话持有唯一的 PTY reader goroutine：输出先写有界环形缓冲，再非阻塞
// 投递给当前附着的浏览器连接。WS 断开只 detach（PTY 继续存活），重连 attach
// 时先回放缓冲再接实时流；进程退出、强制关闭或宽限期到才真正 Close。
package database

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// terminalOutBuffer 附着连接的输出队列长度。
const terminalOutBuffer = 64

// terminalLive 一次可重连的数据库终端会话。
type terminalLive struct {
	ID           string    // 会话唯一编号
	InstanceUuid string    // 所属实例 UUID（附着时校验）
	Name         string    // 实例名称
	Type         string    // 归一化数据库类型
	From         string    // 实例来源
	Cli          string    // 自动登录使用的客户端
	StartedAt    time.Time // 建立时刻

	stream   *terminalSession         // 底层 PTY / 容器 exec 流
	ring     *terminalRing            // 输出回放缓冲
	registry *terminalSessionRegistry // 所属注册表（便于独立实例单测）

	mu          sync.RWMutex
	out         chan []byte // 当前附着者的输出通道（nil=已脱离）
	lastSeen    time.Time   // 最近活动时间
	detachedAt  time.Time   // 最近一次脱离时刻
	attached    bool        // 是否有浏览器连接
	closeReason string      // 结束原因

	closeCh   chan struct{}
	closeOnce sync.Once
}

// newTerminalLive 由已建立的底层流创建会话、启动 reader 并登记。
func newTerminalLive(p *terminalParams, stream *terminalSession) *terminalLive {
	now := time.Now()
	s := &terminalLive{
		ID: newTerminalSessionID(), InstanceUuid: p.Uuid, Name: p.Name,
		Type: database.NormalizeType(p.Type), From: p.From, Cli: p.CliPath,
		StartedAt: now, lastSeen: now, stream: stream, registry: terminalSessions,
		ring: newTerminalRing(terminalRingLimit), attached: true,
		closeCh: make(chan struct{}),
	}
	// 初始订阅者：首个 WS 直接 attach 时会替换它，这里先占位避免 reader 无处投递
	s.out = make(chan []byte, terminalOutBuffer)
	s.registry.Add(s)
	go s.readLoop()
	logger.Info(`数据库终端会话建立`,
		zap.String(`session_id`, s.ID), zap.String(`instance`, s.InstanceUuid),
		zap.String(`type`, s.Type), zap.String(`from`, s.From), zap.String(`cli`, s.Cli))
	return s
}

// newTerminalSessionID 生成不可猜测的会话号。
func newTerminalSessionID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err == nil {
		return hex.EncodeToString(buf)
	}
	return hex.EncodeToString([]byte(time.Now().Format(`20060102150405.000000000`)))
}

// readLoop 唯一的 PTY 输出消费者。
func (s *terminalLive) readLoop() {
	if s.stream == nil {
		return
	}
	buf := make([]byte, 8192)
	for {
		n, err := s.stream.Read(buf)
		if n > 0 {
			chunk := append([]byte(nil), buf[:n]...)
			s.mu.Lock()
			s.ring.Write(chunk)
			if s.out != nil {
				select {
				case s.out <- chunk:
				default:
					// 慢客户端：淘汰最旧一块保最新，绝不阻塞 PTY reader
					select {
					case <-s.out:
					default:
					}
					select {
					case s.out <- chunk:
					default:
					}
				}
			}
			s.lastSeen = time.Now()
			s.mu.Unlock()
		}
		if err != nil {
			s.Close(`process_exited`)
			return
		}
	}
}

// Attach 附着一个浏览器连接：先取回放快照，再替换订阅通道。
// 与 readLoop 共用同一把锁，保证「快照之后的块必进新通道」，不丢不重。
func (s *terminalLive) Attach() ([]byte, chan []byte) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detachLocked()
	ch := make(chan []byte, terminalOutBuffer)
	s.out = ch
	s.attached = true
	s.detachedAt = time.Time{}
	s.lastSeen = time.Now()
	return s.ring.Bytes(), ch
}

// Detach 断开当前浏览器连接，保留 PTY 与回放缓冲。
func (s *terminalLive) Detach() {
	s.DetachIf(nil)
}

// DetachIf 仅当 ch 仍是当前附着者时才脱离。
// 旧连接在「被新连接接管」后结束泵接时不能再关掉新连接的输出通道。
func (s *terminalLive) DetachIf(ch chan []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch != nil && s.out != ch {
		return
	}
	s.detachLocked()
	s.attached = false
	s.detachedAt = time.Now()
}

// detachLocked 关闭当前订阅通道（调用方持写锁）。
func (s *terminalLive) detachLocked() {
	if s.out != nil {
		close(s.out)
		s.out = nil
	}
}

// Write 把终端输入写给 PTY。
func (s *terminalLive) Write(data []byte) error {
	if s.stream == nil {
		return ErrTerminalSessionNotFound
	}
	s.mu.Lock()
	s.lastSeen = time.Now()
	s.mu.Unlock()
	_, err := s.stream.Write(data)
	return err
}

// Resize 调整 PTY 窗口。
func (s *terminalLive) Resize(size terminalSize) error {
	if s == nil {
		return nil
	}
	if s.stream == nil || s.stream.Resize == nil {
		return nil
	}
	return s.stream.Resize(size)
}

// Touch 刷新活动时间。
func (s *terminalLive) Touch() {
	s.mu.Lock()
	s.lastSeen = time.Now()
	s.mu.Unlock()
}

// IsAttached 当前是否有浏览器连接。
func (s *terminalLive) IsAttached() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.attached
}

// DetachedAt 最近一次脱离时刻（未脱离返回零值）。
func (s *terminalLive) DetachedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.detachedAt
}

// Closed 返回关闭信号通道。
func (s *terminalLive) Closed() <-chan struct{} { return s.closeCh }

// IsClosed 会话是否已结束（附着前校验，避免连到正在销毁的会话）。
func (s *terminalLive) IsClosed() bool {
	if s == nil {
		return true
	}
	select {
	case <-s.closeCh:
		return true
	default:
		return false
	}
}

// View 转成不含凭据的会话视图。
func (s *terminalLive) View() *database.DBTerminalSessionView {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	last := s.lastSeen
	return &database.DBTerminalSessionView{
		SessionID: s.ID, InstanceUuid: s.InstanceUuid, Name: s.Name,
		Type: s.Type, From: s.From, Cli: s.Cli,
		StartedAt: s.StartedAt.Unix(), LastSeen: last.Unix(), Attached: s.attached,
	}
}

// Close 结束会话（幂等）：通知所有连接、注销注册表、关闭底层流。
func (s *terminalLive) Close(reason string) {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		if strings.Compare(reason, ``) == 0 {
			reason = `closed`
		}
		s.closeReason = reason
		s.detachLocked()
		s.attached = false
		s.lastSeen = time.Now()
		s.mu.Unlock()
		close(s.closeCh)
		reg := s.registry
		if reg == nil {
			reg = terminalSessions
		}
		reg.Remove(s.ID)
		if s.stream != nil {
			_ = s.stream.Close()
		}
		logger.Info(`数据库终端会话结束`,
			zap.String(`session_id`, s.ID), zap.String(`instance`, s.InstanceUuid),
			zap.String(`reason`, reason))
	})
}
