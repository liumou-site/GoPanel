// metrics_stream.go 宿主机实时指标 WebSocket 推流：连接建立后的推帧与收尾。
//
// 票据签发与核销见 metrics_ticket.go（与容器终端 / 日志流同构，便于横向对照）。
package sysinfo

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// wsMetricsFrame 服务端 → 客户端 JSON 帧。
//
// Data 承载不同流的载荷（metrics 流为 *Metrics，panel 流为 *PanelRuntime），
// 用 any 保持同一套会话 / 泵 / 票据基建服务多条实时流。
type wsMetricsFrame struct {
	Event string `json:"event"` // metrics / panel / error / ping
	Data  any    `json:"data,omitempty"`
	Msg   string `json:"message,omitempty"`
}

// panelEventData 主程序运行信息流的事件名。
const panelEventData = `panel`

// metricsConfig 客户端可选下发的连接配置（省略则用服务端默认间隔）。
type metricsConfig struct {
	IntervalMs int `json:"interval_ms"` // 期望推送间隔（毫秒，越界收敛到 [500, 30000]）
}

// outFrame writer goroutine 的出站帧（文本 JSON 或 ping 控制帧）。
type outFrame struct {
	msgType int
	payload []byte
}

// pushInterval 收敛客户端下发的间隔，非法或缺省返回默认值。
func pushInterval(cfg metricsConfig) time.Duration {
	if cfg.IntervalMs <= 0 {
		return DefaultPushInterval
	}
	d := time.Duration(cfg.IntervalMs) * time.Millisecond
	if d < minPushInterval {
		return minPushInterval
	}
	if d > maxPushInterval {
		return maxPushInterval
	}
	return d
}

// metricsSession 单条实时指标连接的下行状态。
//
// 出站帧全部经 out 通道交给写泵串行写出（gorilla 不允许并发写）；out 只在
// 收尾处关闭，且关闭前已等全部发送方退出，杜绝向已关闭通道发送。
type metricsSession struct {
	svc       *Service        // 指标采集服务
	ws        *websocket.Conn // 已升级的浏览器连接
	out       chan outFrame   // 出站帧通道
	failed    chan struct{}   // 写泵失败信号（sync.Once 关闭）
	failOnce  sync.Once
	collector func() wsMetricsFrame // 每个推送周期采集一帧（metrics / panel 流各给各的）
}

// markFailed 标记写泵失败（幂等）。
func (c *metricsSession) markFailed() {
	c.failOnce.Do(func() { close(c.failed) })
}

// send 推一帧 JSON 文本帧；写泵失败返回 false。
func (c *metricsSession) send(frame wsMetricsFrame) bool {
	payload, err := json.Marshal(frame)
	if err != nil {
		return true // 序列化失败仅丢这一帧，不影响连接
	}
	select {
	case c.out <- outFrame{msgType: websocket.TextMessage, payload: payload}:
		return true
	case <-c.failed:
		return false
	}
}

// writePump 出站写泵：文本帧与 ping 一律串行写出，失败即标记并退出。
func (c *metricsSession) writePump(done chan<- struct{}) {
	defer close(done)
	for frame := range c.out {
		_ = c.ws.SetWriteDeadline(time.Now().Add(metricsWriteWait))
		if err := c.ws.WriteMessage(frame.msgType, frame.payload); err != nil {
			c.markFailed()
			return
		}
	}
}

// readPump 读泵：客户端可下发 {interval_ms} 调整推送节奏，pong 续期读超时；
// 间隔变更经 reset 通道交给推送循环，无需重连。
func (c *metricsSession) readPump(reset chan<- time.Duration, done chan<- struct{}) {
	defer close(done)
	c.ws.SetReadLimit(metricsMaxMessage)
	_ = c.ws.SetReadDeadline(time.Now().Add(metricsPongWait))
	c.ws.SetPongHandler(func(string) error {
		return c.ws.SetReadDeadline(time.Now().Add(metricsPongWait))
	})
	for {
		msgType, data, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		if msgType != websocket.TextMessage {
			continue
		}
		var cfg metricsConfig
		if json.Unmarshal(data, &cfg) != nil {
			c.send(wsMetricsFrame{Event: metricsEventError, Msg: `连接配置解析失败，请下发合法的 JSON`})
			continue
		}
		select {
		case reset <- pushInterval(cfg):
		default: // 已有待处理间隔变更时丢弃旧的，以最新一次为准
		}
	}
}

// pushLoop 推送循环：按 ticker 推指标、按 ping 周期保活；
// 读泵退出或写泵失败即结束。
func (c *metricsSession) pushLoop(reset <-chan time.Duration, readDone, writerFailed <-chan struct{}) {
	ticker := time.NewTicker(DefaultPushInterval)
	defer ticker.Stop()
	ping := time.NewTicker(metricsPingPeriod)
	defer ping.Stop()
	for {
		select {
		case <-readDone:
			return
		case <-writerFailed:
			return
		case d := <-reset:
			ticker.Reset(d)
		case <-ticker.C:
			if !c.send(c.collector()) {
				return
			}
		case <-ping.C:
			select {
			case c.out <- outFrame{msgType: websocket.PingMessage}:
			default:
			}
		}
	}
}

// ServeMetricsStream 处理实时指标流请求：核销票据 → 升级 WS → 定时推指标。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级后接管连接并返回 nil。
func (s *Service) ServeMetricsStream(w http.ResponseWriter, r *http.Request) error {
	return s.serveStream(w, r, func() wsMetricsFrame {
		return wsMetricsFrame{Event: metricsEventData, Data: s.Metrics()}
	})
}

// ServePanelStream 主程序运行信息实时流（面板进程自身的 CPU / 内存 / GC 等，
// 见 PanelRuntime）：与指标流同一套票据与会话基建，事件名为 panel。
func (s *Service) ServePanelStream(w http.ResponseWriter, r *http.Request) error {
	return s.serveStream(w, r, func() wsMetricsFrame {
		return wsMetricsFrame{Event: panelEventData, Data: s.PanelRuntime()}
	})
}

// serveStream 通用实时流：核销票据 → 升级 → 按 collector 周期推帧。
func (s *Service) serveStream(w http.ResponseWriter, r *http.Request, collector func() wsMetricsFrame) error {
	if err := consumeMetricsTicket(r.URL.Query().Get(`ticket`)); err != nil {
		return err
	}
	ws, err := metricsTicketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	// 连接最终由本函数关闭：正常收尾后对端已收到关闭帧，此处错误已无意义，显式忽略
	defer func() { _ = ws.Close() }()

	// 出站通道容量取 8：推送间隔最小 500ms、每帧几 KB，正常消费下永不积压；
	// 积压只可能出现在客户端读不过来时，此时由写超时兜底断开。
	sess := &metricsSession{
		svc: s, ws: ws, collector: collector,
		out:    make(chan outFrame, 8),
		failed: make(chan struct{}),
	}
	writerDone := make(chan struct{})
	go sess.writePump(writerDone)

	var wg sync.WaitGroup
	reset := make(chan time.Duration, 1)
	readDone := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		sess.readPump(reset, readDone)
	}()

	// 首帧立即推送，前端不必空等一个间隔周期
	if sess.send(collector()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sess.pushLoop(reset, readDone, sess.failed)
		}()
	}

	// 等待结束信号：读泵退出（对端关闭 / 读超时）或写泵失败。
	// 写泵失败时读泵可能仍阻塞在 ReadMessage，故主动关闭连接使其返回。
	select {
	case <-readDone:
	case <-sess.failed:
		_ = ws.Close()
		<-readDone
	}
	// 收尾：等全部发送方退出后再关出站通道，写泵读到关闭后退出
	wg.Wait()
	close(sess.out)
	<-writerDone
	return nil
}
