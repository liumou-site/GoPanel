// Package operationlog 操作日志写入与查询服务。
//
// 写入口径：
//   - 采集点在中间件与登录 handler，本服务只负责「补齐字段 + 异步落库」；
//   - **异步**：审计日志不该给每个写接口多加一次数据库往返，也不该因为
//     库忙/库挂了就让业务请求失败（记录失败只打应用日志）；
//   - **不记内容**：不落请求体、响应体与查询串里的敏感值，只记路径、账号、
//     来源、结果与耗时（详见 model/nging.OperationLog 说明）。
package operationlog

import (
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/model/operationlog"
	repo "cnb.cool/liumou178/GoPanel/internal/repository/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"

	"go.uber.org/zap"
)

// Writer 写入接口（便于测试替换）。
type Writer interface {
	Add(m *ngingdata.OperationLog) error
}

// Service 操作日志服务。
type Service struct {
	repo  Writer
	users *user.Repo // 用户名回填（鉴权上下文里只有用户 ID）

	mu      sync.RWMutex
	enabled bool // 是否启用操作日志采集（系统设置项，默认开启）

	// 异步写入的生命周期：wg 让退出/测试能等落库收尾，closed 让收尾后的
	// 写入直接放弃（不再新建 goroutine 去碰可能已关闭的库）。
	wg         sync.WaitGroup
	closed     bool
	workerOnce sync.Once
	queue      chan Entry // 有界队列：写库慢时丢弃而不是无限起 goroutine
}

// operationLogQueueSize 异步日志队列容量。审计日志只尽力而为，队列满时
// 丢弃并打应用日志，避免写库抖动反向拖垮业务请求或耗尽内存。
const operationLogQueueSize = 1024

// 单例（中间件在启动期注册，无法逐请求注入依赖）
var (
	svcOnce sync.Once
	svc     *Service
	svcMu   sync.Mutex // 只保护单例指针本身（Reset 会换掉它）
)

// Svc 返回默认服务实例。
func Svc() *Service {
	svcOnce.Do(func() {
		svc = &Service{repo: repo.New(), users: user.New(), enabled: true}
	})
	svcMu.Lock()
	defer svcMu.Unlock()
	return svc
}

// Reset 丢弃当前单例（等已登记的异步写入收尾后，下次 Svc 重建）。
//
// 只给**测试**用：进程级别的单例在用例之间会互相串味 —— 上一个用例
// 关掉的库、换掉的仓储，下一个用例还在用。生产启动路径不调用它。
func Reset() {
	svcMu.Lock()
	old := svc
	svc = nil
	svcOnce = sync.Once{}
	svcMu.Unlock()
	if old != nil {
		old.Close()
	}
}

// SetRepo 替换仓储（仅测试使用）。
func (s *Service) SetRepo(r Writer) {
	s.mu.Lock()
	s.repo = r
	s.mu.Unlock()
}

// repoOf 取当前仓储（写入前读一次，避免与 SetRepo 并发读写）。
func (s *Service) repoOf() Writer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.repo
}

// SetEnabled 设置采集开关。
func (s *Service) SetEnabled(on bool) {
	s.mu.Lock()
	s.enabled = on
	s.mu.Unlock()
}

// Enabled 当前是否采集。
func (s *Service) Enabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enabled
}

// Entry 一条待写入的操作日志（采集点只需填这几项）。
type Entry struct {
	Category  string // 分类 write/login/block
	Action    string // 动作标识
	UserID    string // 操作账号（用户 ID 或用户名，落库前统一解析为用户名）
	Method    string // HTTP 方法
	Path      string // 请求路径（优先路由模板）
	Status    int    // HTTP 状态码
	Message   string // 结果说明 / 失败原因
	IP        string // 来源 IP
	UserAgent string // User-Agent
	RequestID string // 请求 ID
	CostMs    int64  // 耗时（毫秒）
}

// Record 异步记录一条操作日志（不阻塞调用方，失败只记应用日志）。
//
// ⚠️ 写入必须挂在 wg 上并受 closed 约束，不能裸起 goroutine：
//   - 进程退出（优雅停机）时 Close 先等落库收尾，最后几条审计不会丢；
//   - 测试逐个 case 关库重开时，上一条请求的异步写入不会带着旧连接
//     闯进下一个 case 的库（症状是 `disk I/O error` / `no such table`，
//     却报在与日志毫不相干的业务断言上）。
func (s *Service) Record(e Entry) {
	if s == nil || !s.Enabled() {
		return
	}
	s.startWorker()
	if !s.enqueue(e) {
		logger.Warn(`操作日志队列已满，丢弃一条记录`,
			zap.String(`path`, e.Path), zap.String(`action`, e.Action))
	}
}

// startWorker 惰性启动单写协程（只启动一次）；关闭后不再启动。
func (s *Service) startWorker() {
	s.workerOnce.Do(func() {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
		s.queue = make(chan Entry, operationLogQueueSize)
		q := s.queue
		s.wg.Add(1) // 写协程本身的登记
		s.mu.Unlock()
		go s.worker(q)
	})
}

// worker 串行消费队列；每条记录单独登记，Close 会等队列排空。
func (s *Service) worker(q <-chan Entry) {
	defer s.wg.Done()
	for e := range q {
		s.Write(e)
		s.wg.Done()
	}
}

// enqueue 在持锁状态下投递，避免与 Close 关闭 channel 竞态；队列满返回 false。
func (s *Service) enqueue(e Entry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.queue == nil {
		return false
	}
	// 先登记再投递：避免 worker 极快消费完、Done 先于 Add 执行；队列满时撤销。
	s.wg.Add(1)
	select {
	case s.queue <- e:
		return true
	default:
		s.wg.Done()
		return false
	}
}

// Close 停止接收新的异步写入，并等待已登记的写入落库。
//
// 幂等：多次调用不会 panic，也不会重复等待。丢弃而非阻塞 —— 审计日志
// 只能尽力而为，但不能成为停机或测试收尾的阻塞点。
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		if s.queue != nil {
			close(s.queue)
		}
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// Write 同步写入一条操作日志（清理/脚本等需要立即落库的场景）。
//
// 库未就绪（安装向导阶段）时只记应用日志、不阻塞：审计日志不能成为启动期
// 的阻塞项。采集开关（Enabled）由 Record 判定，Write 代表「调用方已决定
// 要记这一条」，故不重复判断（否则清理动作的留痕会随开关一起消失）。
func (s *Service) Write(e Entry) {
	if s == nil {
		return
	}
	r := s.repoOf()
	if r == nil {
		return
	}
	em := s.build(&e)
	if err := r.Add(em); err != nil {
		logger.Warn(`操作日志写入失败`, zap.Error(err),
			zap.String(`path`, em.Path), zap.String(`action`, em.Action))
	}
}

// build 补齐字段并做长度约束（ENTRY → 实体）。
func (s *Service) build(e *Entry) *ngingdata.OperationLog {
	now := time.Now()
	m := &ngingdata.OperationLog{
		Category:  defaultString(e.Category, ngingdata.OperationCategoryWrite),
		Action:    defaultString(e.Action, ngingdata.OperationActionUnspecified),
		Username:  s.resolveUsername(e.UserID),
		Method:    strings.ToUpper(e.Method),
		Path:      truncate(e.Path, operationlog.MaxPathLen),
		Status:    e.Status,
		Success:   successFlag(e.Status),
		Message:   truncate(e.Message, operationlog.MaxMsgLen),
		IpAddress: truncate(e.IP, 100),
		UserAgent: truncate(e.UserAgent, operationlog.MaxUALen),
		RequestId: truncate(e.RequestID, 64),
		CostMs:    e.CostMs,
		Day:       now.Format(`2006-01-02`),
		Created:   util.ToUint(now.Unix()),
	}
	return m
}

// resolveUsername 把鉴权上下文里的用户 ID 解析为用户名。
//
// 面板的会话 / 令牌都以用户名为 ID 签发（auth.SessionUserID），多数情况
// 原样返回；解析失败（如 API Key 通道的标识）就保留原值，宁可记一个陌生
// 标识，也不要丢掉这条审计记录。
func (s *Service) resolveUsername(id string) string {
	id = strings.TrimSpace(id)
	if strings.Compare(id, ``) == 0 {
		return ``
	}
	if s.users == nil {
		return truncate(id, 60)
	}
	u, err := s.users.GetByUsername(id)
	if err != nil || u == nil {
		return truncate(id, 60)
	}
	return truncate(u.Username, 60)
}

// successFlag 状态码 → Y/N（2xx/3xx 视为成功，401/403/429 等一律记失败）。
func successFlag(status int) string {
	if status >= 200 && status < 400 {
		return `Y`
	}
	return `N`
}

// defaultString 空串回退默认值。
func defaultString(v, def string) string {
	if strings.Compare(v, ``) == 0 {
		return def
	}
	return v
}

// truncate 按字节上限截断（列宽约束），不切坏 UTF-8。
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	b := []byte(s)[:max]
	for len(b) > 0 && b[len(b)-1]&0xC0 == 0x80 {
		b = b[:len(b)-1]
	}
	if len(b) > 0 && b[len(b)-1]&0x80 != 0 {
		b = b[:len(b)-1]
	}
	return string(b)
}
