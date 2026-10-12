// hostterm.go 宿主机 Web 终端：一次性票据鉴权 + WebSocket 桥接本机 PTY shell。
//
// 与容器终端（internal/service/docker/terminal.go）同构：浏览器 WebSocket
// 无法携带 Authorization 头，先经登录态接口签发一次性短时效票据，WS 凭票据连接。
// 面板进程直接 fork PTY 运行本机 Shell，全程不经过 sshd —— SSH 服务停止/关闭
// 甚至未安装时仍可在管理后台获得宿主机 Shell（需要面板以 root 运行在宿主机）。
package ssh

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
)

// ErrHostTerminalUnavailable 当前环境不支持宿主机终端（非 Linux 或非 root）
var ErrHostTerminalUnavailable = errors.New(`当前环境不支持宿主机终端（需要 Linux 与 root 权限的宿主机安装）`)

// 终端票据与 WS 参数（与容器终端同口径）
const (
	// hostTermTicketTTL 票据有效期（签发到建立 WS 的窗口期）
	hostTermTicketTTL = 60 * time.Second
	// hostTermTicketBytes 随机票据字节数（hex 编码后 64 字符）
	hostTermTicketBytes = 32
	// hostTermWriteWait 单次写超时
	hostTermWriteWait = 10 * time.Second
	// hostTermPongWait 读超时（收到 pong 续期）
	hostTermPongWait = 60 * time.Second
	// hostTermPingPeriod ping 周期（须小于 pongWait）
	hostTermPingPeriod = 54 * time.Second
	// hostTermMaxMessage 入站消息上限（键盘输入足够）
	hostTermMaxMessage = 32 * 1024
)

// hostTermTicket 票据内容。
type hostTermTicket struct {
	Expires time.Time // 过期时刻
}

var (
	hostTermTicketMu       sync.Mutex
	hostTermTickets        = map[string]hostTermTicket{}
	hostTermTicketUpgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // #nosec G114 -- 票据一次性且 60s 过期
	}
)

// HostTerminalAvailable 当前环境是否可开宿主机终端（Linux + root 即可，
// 不依赖 sshd —— SSH 服务停止/关闭/未安装均不影响）
func HostTerminalAvailable() bool {
	return runtime.GOOS == `linux` && os.Geteuid() == 0
}

// IssueHostTerminalTicket 签发一次性宿主机终端票据，返回票据与过期时间（Unix 秒）。
func IssueHostTerminalTicket() (string, int64, error) {
	if !HostTerminalAvailable() {
		return ``, 0, ErrHostTerminalUnavailable
	}
	buf := make([]byte, hostTermTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(hostTermTicketTTL)
	hostTermTicketMu.Lock()
	hostTermTickets[token] = hostTermTicket{Expires: expires}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for k, t := range hostTermTickets {
		if now.After(t.Expires) {
			delete(hostTermTickets, k)
		}
	}
	hostTermTicketMu.Unlock()
	return token, expires.Unix(), nil
}

// consumeHostTerminalTicket 核销票据（单次有效）。
func consumeHostTerminalTicket(token string) error {
	token = strings.TrimSpace(token)
	if token == `` {
		return errors.New(`连接票据无效或已被使用`)
	}
	hostTermTicketMu.Lock()
	t, ok := hostTermTickets[token]
	if ok {
		delete(hostTermTickets, token)
	}
	hostTermTicketMu.Unlock()
	if !ok {
		return errors.New(`连接票据无效或已被使用`)
	}
	if time.Now().After(t.Expires) {
		return errors.New(`连接票据已过期，请重新发起连接`)
	}
	return nil
}

// hostShell 选择本机可用的 Shell：SHELL 环境变量优先，回退 bash / sh。
func hostShell() (string, error) {
	if sh := strings.TrimSpace(os.Getenv(`SHELL`)); sh != `` {
		if p, err := exec.LookPath(sh); err == nil {
			return p, nil
		}
	}
	for _, cand := range []string{`/bin/bash`, `/usr/bin/bash`, `/bin/sh`} {
		if p, err := exec.LookPath(cand); err == nil {
			return p, nil
		}
	}
	return ``, errors.New(`未找到可用的 Shell（bash/sh），无法建立宿主机终端`)
}

// hostTermResizeMessage 前端文本帧窗口尺寸消息（与容器终端协议一致）。
type hostTermResizeMessage struct {
	Type string `json:"type"` // 消息类型（固定 resize）
	Cols int    `json:"cols"` // 终端列数
	Rows int    `json:"rows"` // 终端行数
}

// ServeHostTerminal 处理宿主机终端请求：核销票据 → fork PTY 运行本机 Shell
// → 升级 WS → 泵接。升级前的失败以 error 返回（由调用方写 JSON 响应）；
// 升级成功后接管连接并返回 nil。
func ServeHostTerminal(w http.ResponseWriter, r *http.Request) error {
	if err := consumeHostTerminalTicket(r.URL.Query().Get(`ticket`)); err != nil {
		return err
	}
	shell, err := hostShell()
	if err != nil {
		return err
	}
	cmd, ptmx, err := startHostPTY(shell)
	if err != nil {
		return err
	}
	logger.Info(`宿主机终端连接建立`,
		zap.String(`shell`, shell), zap.String(`remote`, r.RemoteAddr))
	defer func() {
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	rows, cols := hostTermSizeFromQuery(r)
	_ = pty.Setsize(ptmx, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})

	ws, err := hostTermTicketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	ptyClosed := pumpPTYToWS(ws, ptmx)
	wsDone := pumpWSToPTY(ws, ptmx)
	go keepAlivePing(ws)

	select {
	case <-wsDone:
	case <-ptyClosed:
	case <-r.Context().Done():
	}
	return nil
}

// hostTermSizeFromQuery 从查询参数解析初始终端尺寸（缺省 80x24，越界回落默认值）。
func hostTermSizeFromQuery(r *http.Request) (rows, cols uint16) {
	rows, cols = 24, 80
	if v, err := strconv.Atoi(r.URL.Query().Get(`rows`)); err == nil && v >= 2 && v <= 500 {
		rows = uint16(v)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get(`cols`)); err == nil && v >= 2 && v <= 500 {
		cols = uint16(v)
	}
	return rows, cols
}

// startHostPTY 启动宿主机 Shell 并返回命令与 PTY 主设备。
func startHostPTY(shell string) (*exec.Cmd, *os.File, error) {
	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(), `TERM=xterm-256color`)
	// 起始工作目录取面板用户 HOME（root 安装时即 /root），失败则跟随服务进程
	if home, herr := os.UserHomeDir(); herr == nil && home != `` {
		cmd.Dir = home
	}
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, nil, errors.New(`启动宿主机 Shell 失败: ` + err.Error())
	}
	return cmd, ptmx, nil
}

// pumpPTYToWS PTY 输出 -> WS（二进制帧）。
func pumpPTYToWS(ws *websocket.Conn, ptmx *os.File) chan error {
	ptyClosed := make(chan error, 2)
	go func() {
		buf := make([]byte, 8192)
		for {
			n, readErr := ptmx.Read(buf)
			if n > 0 {
				_ = ws.SetWriteDeadline(time.Now().Add(hostTermWriteWait))
				if werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					ptyClosed <- werr
					return
				}
			}
			if readErr != nil {
				ptyClosed <- readErr
				return
			}
		}
	}()
	return ptyClosed
}

// pumpWSToPTY WS -> PTY 输入；文本帧为 resize 控制消息，二进制帧为键盘输入。
func pumpWSToPTY(ws *websocket.Conn, ptmx *os.File) chan struct{} {
	wsDone := make(chan struct{})
	go func() {
		defer close(wsDone)
		ws.SetReadLimit(hostTermMaxMessage)
		_ = ws.SetReadDeadline(time.Now().Add(hostTermPongWait))
		ws.SetPongHandler(func(string) error {
			return ws.SetReadDeadline(time.Now().Add(hostTermPongWait))
		})
		for {
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			if msgType == websocket.TextMessage {
				var rm hostTermResizeMessage
				if json.Unmarshal(data, &rm) == nil && rm.Type == `resize` &&
					rm.Cols > 0 && rm.Cols <= 500 && rm.Rows > 0 && rm.Rows <= 500 {
					_ = pty.Setsize(ptmx, &pty.Winsize{Rows: uint16(rm.Rows), Cols: uint16(rm.Cols)})
					continue
				}
			}
			if _, err := ptmx.Write(data); err != nil {
				return
			}
		}
	}()
	return wsDone
}

// keepAlivePing 周期性发送 WS ping 保活。
func keepAlivePing(ws *websocket.Conn) {
	ticker := time.NewTicker(hostTermPingPeriod)
	defer ticker.Stop()
	for range ticker.C {
		_ = ws.SetWriteDeadline(time.Now().Add(hostTermWriteWait))
		if err := ws.WriteMessage(websocket.PingMessage, nil); err != nil {
			return
		}
	}
}
