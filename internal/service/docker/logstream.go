// logstream.go 容器 / 编排日志 WebSocket 流：一次性票据鉴权 + 配置驱动推流。
//
// 与容器终端同构：先经登录态接口签发一次性短时效票据，WS 凭票据连接；
// 连接建立后由客户端下发日志配置（JSON 文本帧），服务端按配置推流。
// 同一连接可反复下发新配置（服务端停旧流起新流），前端切换参数无需重连。
// 所有出站帧统一经单个 writer goroutine 串行写出，避免并发写 WS。
package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	dockerdata "cnb.cool/liumou.site/GoPanel/internal/model/docker"
)

// 日志流票据错误哨兵。
var (
	// ErrLogStreamTicketInvalid 票据无效或已被使用
	ErrLogStreamTicketInvalid = errors.New(`连接票据无效或已被使用`)
	// ErrLogStreamTicketExpired 票据已过期
	ErrLogStreamTicketExpired = errors.New(`连接票据已过期，请重新发起连接`)
)

// WS 日志流帧事件。
const (
	logEventStart = `start` // 服务端确认配置、开始推流
	logEventLine  = `line`  // 单行日志（data 为内容，container 为来源容器）
	logEventError = `error` // 流错误（data 为说明）
	logEventEnd   = `end`   // 流结束（非 follow 读完 / 出错 / 被新配置替换）
	logEventPing  = `ping`  // 保活（服务端主动）
)

// logStreamTicket 票据内容。
type logStreamTicket struct {
	Expires time.Time
}

var (
	logStreamTicketMu sync.Mutex
	logStreamTickets  = map[string]logStreamTicket{}
	logStreamUpgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // 票据一次性且 60s 过期
	}
)

// IssueLogStreamTicket 签发一次性日志流票据，返回票据与过期时间（Unix 秒）。
func IssueLogStreamTicket() (string, int64, error) {
	buf := make([]byte, terminalTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(terminalTicketTTL)
	logStreamTicketMu.Lock()
	defer logStreamTicketMu.Unlock()
	logStreamTickets[token] = logStreamTicket{Expires: expires}
	now := time.Now()
	for k, t := range logStreamTickets {
		if now.After(t.Expires) {
			delete(logStreamTickets, k)
		}
	}
	return token, expires.Unix(), nil
}

// consumeLogStreamTicket 核销票据（单次有效）。
func consumeLogStreamTicket(token string) error {
	token = strings.TrimSpace(token)
	if token == `` {
		return ErrLogStreamTicketInvalid
	}
	logStreamTicketMu.Lock()
	t, ok := logStreamTickets[token]
	if ok {
		delete(logStreamTickets, token)
	}
	logStreamTicketMu.Unlock()
	if !ok {
		return ErrLogStreamTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ErrLogStreamTicketExpired
	}
	return nil
}

// wsLogFrame 服务端 → 客户端 JSON 帧。
type wsLogFrame struct {
	Event     string `json:"event"`               // start / line / error / end / ping
	Data      string `json:"data,omitempty"`      // line：日志行；error：说明
	Container string `json:"container,omitempty"` // line：来源容器名
}

// outFrame writer goroutine 的出站帧（文本 JSON 或 ping 控制帧）。
type outFrame struct {
	msgType int
	payload []byte
}

// ServeLogStream 处理日志流请求：核销票据 → 升级 WS → 按客户端配置推流。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级后接管连接并返回 nil。
func (s *Service) ServeLogStream(w http.ResponseWriter, r *http.Request) error {
	if err := consumeLogStreamTicket(r.URL.Query().Get(`ticket`)); err != nil {
		return err
	}
	ws, err := logStreamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer ws.Close()

	out := make(chan outFrame, 512)
	writerFailed := make(chan struct{})
	var failOnce sync.Once
	fail := func() { failOnce.Do(func() { close(writerFailed) }) }

	// 出站写泵：全部文本帧与 ping 由此 goroutine 串行写出
	go func() {
		for frame := range out {
			_ = ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if err := ws.WriteMessage(frame.msgType, frame.payload); err != nil {
				fail()
				return
			}
		}
	}()
	// 保活 ping（走同一出站通道；pong 由读泵续期读超时）
	pingStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(wsPingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				select {
				case out <- outFrame{msgType: websocket.PingMessage}:
				case <-writerFailed:
					return
				case <-pingStop:
					return
				}
			case <-pingStop:
				return
			}
		}
	}()

	// send 推帧：慢消费者由写超时 / ctx 取消兜底，不丢帧也不永久阻塞
	send := func(ctx context.Context, frame wsLogFrame) bool {
		payload, err := json.Marshal(frame)
		if err != nil {
			return true
		}
		select {
		case out <- outFrame{msgType: websocket.TextMessage, payload: payload}:
			return true
		case <-writerFailed:
			return false
		case <-ctx.Done():
			return false
		}
	}

	// 日志流管理：新配置替换旧流（cancel 旧 goroutine 再起新的）
	var streamMu sync.Mutex
	var streamCancel context.CancelFunc
	var streamWG sync.WaitGroup
	startStream := func(q dockerdata.LogQuery) {
		streamMu.Lock()
		if streamCancel != nil {
			streamCancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		streamCancel = cancel
		streamWG.Add(1)
		streamMu.Unlock()
		go func() {
			defer streamWG.Done()
			defer cancel()
			if !send(ctx, wsLogFrame{Event: logEventStart}) {
				return
			}
			err := s.StreamLogs(ctx, q, func(l dockerdata.LogLine) {
				send(ctx, wsLogFrame{Event: logEventLine, Data: l.Data, Container: l.Container})
			})
			if err != nil && ctx.Err() == nil {
				send(ctx, wsLogFrame{Event: logEventError, Data: err.Error()})
			}
			send(ctx, wsLogFrame{Event: logEventEnd})
		}()
	}

	// 读泵：文本帧为日志配置 JSON；pong 续期读超时
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		ws.SetReadLimit(wsMaxMessage)
		_ = ws.SetReadDeadline(time.Now().Add(wsPongWait))
		ws.SetPongHandler(func(string) error {
			return ws.SetReadDeadline(time.Now().Add(wsPongWait))
		})
		for {
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if msgType != websocket.TextMessage {
				continue
			}
			var q dockerdata.LogQuery
			if json.Unmarshal(data, &q) != nil {
				ctx := context.Background()
				send(ctx, wsLogFrame{Event: logEventError, Data: `日志配置解析失败，请下发合法的 JSON 配置`})
				continue
			}
			startStream(q)
		}
	}()

	<-readDone
	// 连接结束：停 ping → 停流 → 收尾后关闭出站通道（顺序保证无发送方残留）
	close(pingStop)
	streamMu.Lock()
	if streamCancel != nil {
		streamCancel()
	}
	streamMu.Unlock()
	streamWG.Wait()
	close(out)
	return nil
}
