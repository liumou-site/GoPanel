// session_live.go 在线会话（进程内运行态对象）。
//
// LiveSession 只承载运行期状态：录制器、旁观者、关闭信号与活跃时间。
// 它不做任何数据库访问——落库统一由 service 层经仓储完成。
package bastion

import (
	"strings"
	"sync"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// Monitor 旁观者连接（只读）。
type Monitor struct {
	Key  string             // 旁观者唯一标识（用于注销）
	Send func([]byte) error // 向旁观者推送一帧终端数据的回调
}

// LiveSession 一次进行中的 SSH 会话。
type LiveSession struct {
	SessionID string    // 会话唯一编号
	HostUuid  string    // 受管主机 UUID
	HostName  string    // 主机显示名称
	HostAddr  string    // 主机连接地址
	Account   string    // 面板登录账号
	Username  string    // 远端 SSH 用户名
	ClientIP  string    // 客户端 IP
	Protocol  string    // 接入协议
	StartedAt time.Time // 会话开始时刻

	mu          sync.RWMutex       // 读写锁，保护运行态字段
	recorder    *SessionRecorder   // 终端录制器
	monitors    map[string]Monitor // 旁观连接集合
	closeCh     chan struct{}      // 关闭信号通道（Close 后可读）
	closeOnce   sync.Once          // 保证 Close 幂等
	closeReason string             // 结束原因（user/admin/error）
	lastSeen    time.Time          // 最近一次活跃时刻（用于空闲判定）
	cols        int                // 终端列数
	rows        int                // 终端行数
	fullScreen  bool               // 是否处于全屏程序界面（vim/less/top）
}

// NewLiveSession 依据会话入参构建运行态对象（尚未注册）。
func NewLiveSession(sessionID string, in *SessionOpenInput) *LiveSession {
	now := time.Now()
	s := &LiveSession{
		SessionID: sessionID,
		StartedAt: now,
		lastSeen:  now,
		monitors:  map[string]Monitor{},
		closeCh:   make(chan struct{}),
		Protocol:  bastiondata.ProtocolSSH,
	}
	if in != nil {
		s.HostUuid = in.HostUuid
		s.HostName = in.HostName
		s.HostAddr = in.HostAddr
		s.Account = in.Account
		s.Username = in.Username
		s.ClientIP = in.ClientIP
		if strings.Compare(in.Protocol, ``) != 0 {
			s.Protocol = in.Protocol
		}
	}
	return s
}

// Touch 续期（输入与输出事件都会调用），用于空闲超时判定。
func (s *LiveSession) Touch() {
	s.mu.Lock()
	s.lastSeen = time.Now()
	s.mu.Unlock()
}

// IdleFor 距上次活跃的时长。
func (s *LiveSession) IdleFor() time.Duration {
	s.mu.RLock()
	last := s.lastSeen
	s.mu.RUnlock()
	if last.IsZero() {
		return 0
	}
	return time.Since(last)
}

// Duration 会话已持续时长。
func (s *LiveSession) Duration() time.Duration { return time.Since(s.StartedAt) }

// AttachRecorder 绑定录制器。
func (s *LiveSession) AttachRecorder(r *SessionRecorder) {
	s.mu.Lock()
	s.recorder = r
	s.mu.Unlock()
}

// Recorder 返回已绑定的录制器（可能为 nil）。
func (s *LiveSession) Recorder() *SessionRecorder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recorder
}

// Resize 记录窗口变化并同步给录制器。
func (s *LiveSession) Resize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	s.mu.Lock()
	s.cols, s.rows = cols, rows
	rec := s.recorder
	s.mu.Unlock()
	rec.WriteResize(cols, rows)
}

// InitSize 记录初始窗口尺寸（不产生录制事件，供会话建立时调用）。
func (s *LiveSession) InitSize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	s.mu.Lock()
	s.cols, s.rows = cols, rows
	s.mu.Unlock()
}

// Size 最近一次已知窗口尺寸（默认 80x24）。
func (s *LiveSession) Size() (cols, rows int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cols <= 0 || s.rows <= 0 {
		return 80, 24
	}
	return s.cols, s.rows
}

// WriteOutput 记录终端输出并把同一帧分发给全部旁观者。
func (s *LiveSession) WriteOutput(b []byte) {
	if len(b) == 0 {
		return
	}
	s.Touch()
	s.mu.RLock()
	rec := s.recorder
	peers := make([]Monitor, 0, len(s.monitors))
	for _, m := range s.monitors {
		peers = append(peers, m)
	}
	s.mu.RUnlock()

	s.trackScreenMode(b) // 全屏状态先更新：录制与旁观不受影响，只影响命令提取
	rec.WriteOutput(b)
	for _, m := range peers {
		if err := m.Send(b); err != nil {
			s.RemoveMonitor(m.Key)
		}
	}
}

// AddMonitor 挂载旁观者，返回注销函数。
func (s *LiveSession) AddMonitor(key string, send func([]byte) error) func() {
	if s == nil {
		return func() {}
	}
	if strings.Compare(key, ``) == 0 || send == nil {
		return func() {}
	}
	s.mu.Lock()
	s.monitors[key] = Monitor{Key: key, Send: send}
	s.mu.Unlock()
	return func() { s.RemoveMonitor(key) }
}

// RemoveMonitor 注销旁观者。
func (s *LiveSession) RemoveMonitor(key string) {
	s.mu.Lock()
	delete(s.monitors, key)
	s.mu.Unlock()
}

// MonitorCount 当前旁观人数。
func (s *LiveSession) MonitorCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.monitors)
}

// Close 请求结束会话（幂等）；reason 取值见 CloseBy* 常量。
func (s *LiveSession) Close(reason string) {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		if strings.Compare(reason, ``) == 0 {
			reason = bastiondata.CloseBySelf
		}
		s.closeReason = reason
		s.mu.Unlock()
		close(s.closeCh)
	})
}

// Closed 返回关闭信号通道（关闭后立即可读）。
func (s *LiveSession) Closed() <-chan struct{} {
	if s == nil {
		return nil
	}
	return s.closeCh
}

// CloseReason 返回结束方式（未关闭时为空串）。
func (s *LiveSession) CloseReason() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closeReason
}
