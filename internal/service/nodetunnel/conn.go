// conn.go 隧道连接：一条子节点→主节点的 WebSocket 长连接，承载 REST 往返
// 与 WebSocket 桥两类语义（协议定义见 internal/model/nodetunnel）。
//
// 两端共用本结构体，靠回调区分角色：
//   - 主节点（服务端）：注册表持有 Conn；onRequest/onWSOpen 恒为 nil，
//     RoundTrip / ServeUpgrade 供网关调用；
//   - 子节点（客户端）：拨号成功后持有 Conn；onRequest 把请求交给本机
//     /api/agent/* 链路执行，onWSOpen 拨号本机 agent WS 建立桥。
package nodetunnel

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

// 连接保活与超时参数。
const (
	// writeWait 单次写帧 / 写控制帧的等待上限。
	writeWait = 10 * time.Second
	// pendingCapacity 同一时刻允许的在途 REST 请求数（并发资源页 + 监控采样）。
	pendingCapacity = 64
	// requestExecTimeout 子节点侧执行单个入站请求 / 建立一条 WS 桥的预算上限。
	requestExecTimeout = 30 * time.Second
)

// errConnClosed 连接已关闭（transport 层转换为 HTTP 502 语义由调用方兜底）。
var errConnClosed = connClosedError{}

// errTooManyPending 在途请求超过上限。刻意与「连接已关闭」分开报：
// 过载和断线在日志里必须能区分，否则排障会朝完全错误的方向去查。
var errTooManyPending = errors.New(`节点隧道在途请求过多`)

type connClosedError struct{}

func (connClosedError) Error() string { return `节点隧道连接已关闭` }

// RequestHandler 子节点侧处理一个 REST 请求并返回响应（主节点侧为 nil）。
type RequestHandler func(ctx context.Context, req *nd.Req) *nd.Resp

// WSOpenHandler 子节点侧建立一条 WS 桥（主节点侧为 nil）；返回错误时向主节点
// 回发 ws_close 收敛桥。
type WSOpenHandler func(ctx context.Context, open *nd.WSOpen, sid string) error

// Conn 一条节点隧道连接。
type Conn struct {
	Uuid string
	ws   *websocket.Conn

	// onRequest / onWSOpen 子节点侧注入的回调。
	onRequest RequestHandler
	onWSOpen  WSOpenHandler
	// onClose 连接彻底关闭的回调（主节点：从注册表移除）。
	onClose func(uuid string)

	writeMu   sync.Mutex
	pendMu    sync.Mutex
	pending   map[string]chan *nd.Resp
	bridgesMu sync.Mutex
	bridges   map[string]*WireBridge

	closeOnce sync.Once
	closed    chan struct{}
}

// NewConn 创建隧道连接（ws 为已升级（服务端）或已拨号（客户端）的连接）。
func NewConn(uuid string, ws *websocket.Conn) *Conn {
	return &Conn{
		Uuid:    uuid,
		ws:      ws,
		pending: map[string]chan *nd.Resp{},
		bridges: map[string]*WireBridge{},
		closed:  make(chan struct{}),
	}
}

// SetRequestHandler 注入 REST 请求处理回调（子节点侧）。
func (c *Conn) SetRequestHandler(h RequestHandler) { c.onRequest = h }

// SetWSOpenHandler 注入 WS 桥开启回调（子节点侧）。
func (c *Conn) SetWSOpenHandler(h WSOpenHandler) { c.onWSOpen = h }

// SetCloseHandler 注入连接关闭回调（主节点侧：从注册表移除）。
func (c *Conn) SetCloseHandler(h func(uuid string)) { c.onClose = h }

// Closed 连接已关闭的信号。
func (c *Conn) Closed() <-chan struct{} { return c.closed }

// Send 序列化一帧并写出（gorilla 不允许并发写，统一走写锁）。
func (c *Conn) Send(msg *nd.Message) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return c.ws.WriteMessage(websocket.TextMessage, payload)
}

// RoundTrip 发送一个 REST 请求并等待响应（主节点侧调用）。
// ctx 取消 / 连接关闭 / 超时均返回错误；节点在子节点侧执行失败时返回
// 非 2xx 的 Resp（与 HTTP 语义一致，由调用方按状态码处理）。
func (c *Conn) RoundTrip(ctx context.Context, req *nd.Req) (*nd.Resp, error) {
	if req.Id == `` {
		req.Id = newConnID()
	}
	ch := make(chan *nd.Resp, 1)
	c.pendMu.Lock()
	if len(c.pending) >= pendingCapacity {
		c.pendMu.Unlock()
		return nil, errTooManyPending
	}
	c.pending[req.Id] = ch
	c.pendMu.Unlock()

	if err := c.Send(&nd.Message{Kind: nd.KindRequest, Req: req}); err != nil {
		c.dropPending(req.Id)
		return nil, err
	}
	select {
	case resp := <-ch:
		if resp == nil {
			return nil, errConnClosed
		}
		return resp, nil
	case <-ctx.Done():
		c.dropPending(req.Id)
		return nil, ctx.Err()
	case <-c.closed:
		c.dropPending(req.Id)
		return nil, errConnClosed
	}
}

// ReadLoop 启动读帧循环（阻塞直至连接关闭）。主节点受理隧道、子节点拨号
// 成功后各起一个 goroutine 调用；连接断开时内部完成统一收尾（在途请求失败、
// 全部桥关闭、注册表移除）。
func (c *Conn) ReadLoop() {
	for {
		mt, data, err := c.ws.ReadMessage()
		if err != nil {
			// 隧道断开是连接级事件：在途请求全部失败、所有桥随之收敛，
			// 没有这行日志，「资源请求 502 / 指标流断开」就找不到共同根因
			logger.Warn(`节点隧道连接断开`,
				zap.String(`node_uuid`, c.Uuid), zap.Error(err))
			break
		}
		if mt != websocket.TextMessage {
			continue
		}
		msg := nd.Message{}
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		switch msg.Kind {
		case nd.KindResp:
			if msg.Resp != nil {
				c.deliver(msg.Resp)
			}
		case nd.KindWSData:
			if b := c.bridge(msg.Sid); b != nil {
				b.tunnelData(msg.Op, msg.Data)
			}
		case nd.KindWSClose:
			if b := c.bridge(msg.Sid); b != nil {
				_ = b.shutdownFromTunnel()
			}
		case nd.KindRequest:
			if c.onRequest != nil && msg.Req != nil {
				req := msg.Req
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), requestExecTimeout)
					defer cancel()
					resp := c.onRequest(ctx, req)
					_ = c.Send(&nd.Message{Kind: nd.KindResp, Resp: resp})
				}()
			}
		case nd.KindWSOpen:
			if c.onWSOpen != nil && msg.Open != nil {
				open, sid := msg.Open, msg.Sid
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), requestExecTimeout)
					defer cancel()
					if err := c.onWSOpen(ctx, open, sid); err != nil {
						_ = c.Send(&nd.Message{Kind: nd.KindWSClose, Sid: sid})
					}
				}()
			}
		case nd.KindHello:
			// 子节点身份已在拨号阶段校验，hello 仅作能力上报，当前无行为
		}
	}
	c.close()
}

// Close 主动关闭连接（两端皆可调用，幂等）。
func (c *Conn) Close() { c.close() }

func (c *Conn) close() {
	c.closeOnce.Do(func() {
		close(c.closed)
		if c.ws != nil {
			_ = c.ws.Close()
		}
		// 在途 REST 请求全部失败：连接没了，等待方不能再挂下去
		c.pendMu.Lock()
		for id, ch := range c.pending {
			delete(c.pending, id)
			ch <- nil
		}
		c.pendMu.Unlock()
		// 全部桥关闭（幂等，各自只关一次）。不能在持有 bridgesMu 时调用桥方法：
		// bridge.finish 会 removeBridge 重新拿同一把非重入锁，必然死锁。
		c.bridgesMu.Lock()
		bridges := make([]*WireBridge, 0, len(c.bridges))
		for _, b := range c.bridges {
			bridges = append(bridges, b)
		}
		c.bridgesMu.Unlock()
		for _, b := range bridges {
			// 连接整体已断，写优雅关闭帧没有意义还可能在对方不读时阻塞；
			// 直接关 socket，让对端读错误立刻恢复。
			b.terminate()
		}
		if c.onClose != nil {
			c.onClose(c.Uuid)
		}
	})
}

func (c *Conn) dropPending(id string) {
	c.pendMu.Lock()
	delete(c.pending, id)
	c.pendMu.Unlock()
}

func (c *Conn) deliver(resp *nd.Resp) {
	c.pendMu.Lock()
	ch := c.pending[resp.Id]
	delete(c.pending, resp.Id)
	c.pendMu.Unlock()
	if ch != nil {
		ch <- resp
	}
}
