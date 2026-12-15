// tunnel.go 子节点隧道客户端：主动向主节点建立 WebSocket 反向长连接并持续
// 重试。
//
// 适配场景：主节点无法主动连接子节点（NAT / 防火墙 / 无公网地址）。面板启动
// 后本机若已接入主节点，客户端即周期拨号 <master>/api/agent/tunnel（携带节点
// 专属 API Key），断线按指数退避无限重连，主节点重连首帧回 hello；此后主节点
// 的检测/采样/资源请求全部经这条隧道下发，由 tunnelRequest 在本进程内执行
// /api/agent/* 路由（完整走 agent 链中间件，日志审计不绕行，见 tunnel_exec.go）。
//
// WS 桥（实时指标流等）：主节点发来 ws_open 时，用同一枚本机 Key 拨号本机
// agent WS 端点，两侧全双工透传——浏览器到子节点本机之间保持与「直接反代
// Upgrade」一致的语义。
package nodeagent

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// 隧道重连 / 超时参数。
const (
	// tunnelScanInterval 未接入或等待期的扫描间隔。
	tunnelScanInterval = 3 * time.Second
	// tunnelRetryBase 拨号失败的起始退避。
	tunnelRetryBase = 2 * time.Second
	// tunnelRetryMax 退避上限（从此保持恒定频率重试，不再加长）。
	tunnelRetryMax = 30 * time.Second
	// tunnelHandshakeTimeout 单次 WebSocket 握手上限。
	tunnelHandshakeTimeout = 10 * time.Second
)

// SetLocalEngine 注入本机路由引擎（进程内执行 agent 请求用；server 装配时调用）。
func (s *Service) SetLocalEngine(e *gin.Engine) {
	s.tunnelMu.Lock()
	s.engine = e
	s.tunnelMu.Unlock()
}

// SetLocalPort 注入本机 API 监听端口（WS 桥回环拨号用；server 装配时调用）。
func (s *Service) SetLocalPort(port int) {
	s.tunnelMu.Lock()
	s.port = port
	s.tunnelMu.Unlock()
}

// 全局「唯一活跃隧道客户端」协调：同一进程内可能多次装配面板实例（测试、
// 热加载或未来多实例形态），每个实例的 nodeagent 服务都会启动隧道循环。如果
// 让它们都按共享库里的主节点地址拨号，会在主节点注册表上互相顶替、隧道抖动。
// 因此 StartTunnel 时先关停上一实例的循环，保证任意时刻最多一条出站隧道。
var (
	tunnelMu   sync.Mutex
	tunnelStop chan struct{}
)

// StartTunnel 启动子节点隧道客户端（幂等，单例）。未接入主节点时静默扫描，
// 不会产生任何网络流量；同一进程内后装配的实例调用时先停掉前一个循环。
func (s *Service) StartTunnel() {
	s.tunnelOnce.Do(func() {
		tunnelMu.Lock()
		if tunnelStop != nil {
			close(tunnelStop) // 停掉上一实例的循环（见 tunnelLoop 的 stop 分支）
		}
		stop := make(chan struct{})
		tunnelStop = stop
		tunnelMu.Unlock()
		go s.tunnelLoop(stop)
	})
}

// StopTunnel 停止隧道循环并断开当前连接（测试清理、进程退出时使用）。
// 幂等：未启动或已停止时只关闭当前连接。
func (s *Service) StopTunnel() {
	tunnelMu.Lock()
	if tunnelStop != nil {
		close(tunnelStop)
		tunnelStop = nil
	}
	tunnelMu.Unlock()
	s.closeTunnel()
}

// closeTunnel 主动断开当前活跃隧道（解除接入等场景调用）。
func (s *Service) closeTunnel() {
	s.tunnelMu.Lock()
	conn := s.tunnelConn
	s.tunnelConn = nil
	s.tunnelMu.Unlock()
	if conn != nil {
		logger.Info(`节点隧道主动断开`, zap.String(`node_uuid`, conn.Uuid))
		conn.Close()
		logger.Info(`节点隧道断开完成`, zap.String(`node_uuid`, conn.Uuid))
	}
}

// tunnelLoop 主循环：扫描接入状态 → 拨号 → 阻塞读循环 → 退避重连。
// stop 关闭时立即收敛退出（StartTunnel 会用它停掉上一实例的循环）。
func (s *Service) tunnelLoop(stop <-chan struct{}) {
	delay := tunnelRetryBase
	for {
		select {
		case <-stop:
			s.closeTunnel()
			return
		case <-time.After(delay):
		}
		delay = tunnelRetryBase

		apiKey, nodeUuid, err := s.currentAPIKey()
		if err != nil || strings.Compare(apiKey, ``) == 0 || strings.Compare(nodeUuid, ``) == 0 {
			if err != nil {
				logger.Warn(`节点隧道读取接入凭据失败`,
					zap.String(`node_uuid`, nodeUuid), zap.Error(err))
			} else {
				logger.Debug(`节点隧道等待接入凭据`,
					zap.String(`node_uuid`, nodeUuid), zap.Bool(`api_key`, strings.Compare(apiKey, ``) != 0))
			}
			s.closeTunnel()
			delay = tunnelScanInterval
			continue
		}
		master, err := s.Master()
		if err != nil || strings.Compare(master, ``) == 0 {
			if err != nil {
				logger.Warn(`节点隧道读取主节点地址失败`, zap.Error(err))
			} else {
				logger.Debug(`节点隧道等待主节点地址`)
			}
			s.closeTunnel()
			delay = tunnelScanInterval
			continue
		}
		if s.isSelfMaster(master) {
			// 配置误指向本机（或测试环境把本机地址写进了共享库）：
			// 自连自只会形成无意义隧道并挤占真实子节点的连接，直接跳过
			s.closeTunnel()
			delay = tunnelScanInterval
			continue
		}
		target, err := tunnelWSURL(master)
		if err != nil {
			logger.Warn(`节点隧道拨号地址非法`, zap.String(`master`, master), zap.Error(err))
			delay = tunnelRetryMax
			continue
		}
		header := http.Header{}
		header.Set(nodeagentdata.HeaderAPIKey, apiKey)
		dialer := websocket.Dialer{HandshakeTimeout: tunnelHandshakeTimeout}
		ws, resp, err := dialer.Dial(target, header)
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			logger.Warn(`节点隧道拨号失败，进入退避重试`,
				zap.String(`master`, master), zap.String(`node_uuid`, nodeUuid), zap.Error(err))
			delay = nextBackoff(delay)
			continue
		}
		conn := nodetunnelsvc.NewConn(nodeUuid, ws)
		conn.SetRequestHandler(s.tunnelRequest)
		conn.SetWSOpenHandler(s.tunnelWSOpen)
		s.tunnelMu.Lock()
		s.tunnelConn = conn
		port := s.port
		s.tunnelMu.Unlock()
		// 首帧上报本机信息（身份已在握手阶段校验，hello 仅作能力声明）
		_ = conn.Send(&nd.Message{
			Kind:  nd.KindHello,
			Hello: &nd.Hello{Protocol: nd.ProtocolVersion, Port: port},
		})
		logger.Info(`节点隧道已建立`,
			zap.String(`master`, master), zap.String(`node_uuid`, nodeUuid))
		// 阻塞直至连接断开；断开后指数退避重连。stop 到来时 closeTunnel
		// 关闭连接让 ReadLoop 立即退出。
		watcher := make(chan struct{})
		go func() {
			select {
			case <-stop:
				s.closeTunnel()
			case <-watcher:
			}
		}()
		conn.ReadLoop()
		close(watcher)
		s.closeTunnel()
		logger.Warn(`节点隧道断开，进入退避重连`,
			zap.String(`master`, master), zap.String(`node_uuid`, nodeUuid))
	}
}

// isSelfMaster 判断配置的主节点地址是否就是本机自己（回环地址且端口等于本机
// 监听端口）。典型来源：配置错误把面板地址填成了自己；共享数据库的部署形态
// 下，本机子节点接入配置也会被读到。自连自只会形成无意义隧道，还会用过期的
// 连接顶掉真实子节点，必须跳过。
func (s *Service) isSelfMaster(master string) bool {
	u, err := url.Parse(strings.TrimSpace(master))
	if err != nil || strings.Compare(u.Host, ``) == 0 {
		return false
	}
	port := u.Port()
	if strings.Compare(port, ``) == 0 {
		return false
	}
	s.tunnelMu.Lock()
	localPort := s.port
	s.tunnelMu.Unlock()
	if strings.Compare(port, itoa(localPort)) != 0 {
		return false
	}
	if host := u.Hostname(); strings.EqualFold(host, `localhost`) {
		return true
	} else if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// nextBackoff 指数退避（封顶 tunnelRetryMax）。
func nextBackoff(current time.Duration) time.Duration {
	next := current * 2
	if next > tunnelRetryMax || next <= current {
		return tunnelRetryMax
	}
	return next
}

// tunnelWSURL 把主节点 http(s) 地址规整为隧道 WS 地址。
func tunnelWSURL(master string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(master))
	if err != nil || strings.Compare(u.Host, ``) == 0 {
		return ``, berrors.ErrInvalidInput
	}
	switch strings.ToLower(u.Scheme) {
	case `http`:
		u.Scheme = `ws`
	case `https`:
		u.Scheme = `wss`
	default:
		return ``, berrors.ErrInvalidInput
	}
	u.Path = strings.TrimRight(u.Path, `/`) + nodeagentdata.APIPrefix + nd.TunnelPath
	u.RawQuery = `` // 不继承母地址查询串
	u.Fragment = ``
	return u.String(), nil
}
