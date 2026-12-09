// terminal.go 容器 Web 终端：一次性票据鉴权 + WebSocket 桥接 docker exec。
//
// 浏览器 WebSocket 无法携带 Authorization 头，且不应把长期 Bearer 令牌放进 URL，
// 因此沿用堡垒机终端方案：先经登录态接口签发一次性短时效票据，WS 凭票据连接。
package container

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/moby/moby/client"
)

// 终端票据错误哨兵。
var (
	// ErrTerminalTicketInvalid 票据无效或已被使用
	ErrTerminalTicketInvalid = errors.New(`连接票据无效或已被使用`)
	// ErrTerminalTicketExpired 票据已过期
	ErrTerminalTicketExpired = errors.New(`连接票据已过期，请重新发起连接`)
)

const (
	// terminalTicketTTL 票据有效期（签发到建立 WS 的窗口期）
	terminalTicketTTL = 60 * time.Second
	// terminalTicketBytes 随机票据字节数（hex 编码后 64 字符）
	terminalTicketBytes = 32
	// wsWriteWait 单次写超时
	wsWriteWait = 10 * time.Second
	// wsPongWait 读超时（收到 pong 续期）
	wsPongWait = 60 * time.Second
	// wsPingPeriod ping 周期（须小于 pongWait）
	wsPingPeriod = 54 * time.Second
	// wsMaxMessage 入站消息上限（键盘输入足够）
	wsMaxMessage = 32 * 1024
)

// terminalTicket 票据内容。
type terminalTicket struct {
	Container string    // 目标容器 ID 或名称
	Expires   time.Time // 过期时刻
}

var (
	terminalTicketMu       sync.Mutex
	terminalTickets        = map[string]terminalTicket{}
	terminalTicketUpgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // #nosec G114 -- 票据一次性且 60s 过期
	}
)

// IssueTerminalTicket 为指定容器签发一次性终端票据，返回票据与过期时间（Unix 秒）。
func IssueTerminalTicket(container string) (string, int64, error) {
	buf := make([]byte, terminalTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(terminalTicketTTL)
	terminalTicketMu.Lock()
	terminalTickets[token] = terminalTicket{Container: container, Expires: expires}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for k, t := range terminalTickets {
		if now.After(t.Expires) {
			delete(terminalTickets, k)
		}
	}
	terminalTicketMu.Unlock()
	return token, expires.Unix(), nil
}

// ConsumeTerminalTicket 核销票据（单次有效），成功返回容器 ID 或名称。
func ConsumeTerminalTicket(token string) (string, error) {
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return ``, ErrTerminalTicketInvalid
	}
	terminalTicketMu.Lock()
	t, ok := terminalTickets[token]
	if ok {
		delete(terminalTickets, token)
	}
	terminalTicketMu.Unlock()
	if !ok {
		return ``, ErrTerminalTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ``, ErrTerminalTicketExpired
	}
	return t.Container, nil
}

// resizeMessage 前端文本帧窗口尺寸消息。
type resizeMessage struct {
	Type string `json:"type"` // 消息类型（固定 resize）
	Cols int    `json:"cols"` // 终端列数
	Rows int    `json:"rows"` // 终端行数
}

// ServeDockerTerminal 处理容器终端请求：核销票据 → 创建并启动 exec → 升级 WS → 泵接。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级成功后接管连接并返回 nil。
func (s *Service) ServeDockerTerminal(w http.ResponseWriter, r *http.Request) error {
	containerID, err := ConsumeTerminalTicket(r.URL.Query().Get(`ticket`))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// 容器可能属于其他用户的引擎端点：按归属取客户端，exec 与 resize 共用同一个。
	cli, err := s.clientForRef(containerID)
	if err != nil {
		return err
	}
	defer func() { _ = cli.Close() }()
	rows, cols := terminalSizeFromQuery(r)
	execID, attach, err := startContainerExec(ctx, cli, containerID, client.ConsoleSize{Height: rows, Width: cols})
	if err != nil {
		return err
	}
	defer attach.Close()

	ws, err := terminalTicketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	execClosed := pumpExecToWS(ws, attach)
	wsDone := pumpWSToExec(ctx, terminalBridge{ws: ws, attach: attach, cli: cli, execID: execID.ID})
	pingDone := make(chan struct{})
	go keepAlivePing(ws, pingDone)

	select {
	case <-wsDone:
	case err := <-execClosed:
		_ = err
	case <-r.Context().Done():
	}
	close(pingDone)
	return nil
}

// terminalSizeFromQuery 从查询参数解析初始终端尺寸（缺省 80x24，越界回落默认值）。
func terminalSizeFromQuery(r *http.Request) (rows, cols uint) {
	rows, cols = 24, 80
	if v, err := strconv.Atoi(r.URL.Query().Get(`rows`)); err == nil && v >= 2 && v <= 500 {
		rows = uint(v)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get(`cols`)); err == nil && v >= 2 && v <= 500 {
		cols = uint(v)
	}
	return rows, cols
}

// startContainerExec 在容器内创建并 attach 一个 TTY shell。
func startContainerExec(
	ctx context.Context, cli *client.Client, containerID string, size client.ConsoleSize,
) (client.ExecCreateResult, client.ExecAttachResult, error) {
	var emptyCreate client.ExecCreateResult
	var emptyAttach client.ExecAttachResult
	execID, err := cli.ExecCreate(ctx, containerID, client.ExecCreateOptions{
		AttachStdin: true, AttachStdout: true, AttachStderr: true,
		TTY:         true,
		ConsoleSize: size,
		Env:         []string{`TERM=xterm-256color`},
		Cmd:         []string{`sh`},
	})
	if err != nil {
		return emptyCreate, emptyAttach, errors.New(`创建容器终端失败: ` + err.Error())
	}
	attach, err := cli.ExecAttach(ctx, execID.ID, client.ExecAttachOptions{
		TTY:         true,
		ConsoleSize: size,
	})
	if err != nil {
		return emptyCreate, emptyAttach, errors.New(`连接容器终端失败: ` + err.Error())
	}
	return execID, attach, nil
}

// pumpExecToWS exec stdout -> WS（二进制帧）。
func pumpExecToWS(ws *websocket.Conn, attach client.ExecAttachResult) chan error {
	execClosed := make(chan error, 2)
	go func() {
		buf := make([]byte, 8192)
		for {
			n, readErr := attach.Reader.Read(buf)
			if n > 0 {
				_ = ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
				if werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					execClosed <- werr
					return
				}
			}
			if readErr != nil {
				execClosed <- readErr
				return
			}
		}
	}()
	return execClosed
}

// terminalBridge 容器终端双向泵所需的连接上下文。
type terminalBridge struct {
	ws     *websocket.Conn
	attach client.ExecAttachResult
	cli    *client.Client
	execID string
}

// pumpWSToExec WS -> exec stdin；文本帧为 resize 控制消息，二进制帧为键盘输入。
func pumpWSToExec(ctx context.Context, b terminalBridge) chan struct{} {
	ws, attach := b.ws, b.attach
	wsDone := make(chan struct{})
	go func() {
		defer close(wsDone)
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
			if msgType == websocket.TextMessage {
				var rm resizeMessage
				if json.Unmarshal(data, &rm) == nil && strings.Compare(rm.Type, `resize`) == 0 &&
					rm.Cols > 0 && rm.Cols <= 500 && rm.Rows > 0 && rm.Rows <= 500 {
					_, _ = b.cli.ExecResize(ctx, b.execID, client.ExecResizeOptions{
						Height: uint(rm.Rows), Width: uint(rm.Cols),
					})
					continue
				}
			}
			if _, err := attach.Conn.Write(data); err != nil {
				return
			}
		}
	}()
	return wsDone
}

// keepAlivePing 周期性发送 WS ping 保活；done 关闭后立即退出，避免会话结束后协程滞留。
func keepAlivePing(ws *websocket.Conn, done <-chan struct{}) {
	ticker := time.NewTicker(wsPingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			_ = ws.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if err := ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
