// WebSocket SSH 终端：核销一次性票据后用托管凭据拨号 SSH，
// 请求 PTY 并启动 Shell，登记会话（落库 + 注册 + 录制）后双泵桥接。
package bastion

import (
	"net/http"
	"strconv"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

// WS 会话参数
const (
	wsWriteWait  = 10 * time.Second // 单次写超时
	wsPongWait   = 60 * time.Second // 读超时（收到 pong 续期）
	wsPingPeriod = 54 * time.Second // ping 周期（须小于 pongWait）
	wsMaxMessage = 32 * 1024        // 入站消息上限（键盘输入足够）
	terminalType = `xterm-256color`
)

// resizeMessage 前端文本帧窗口尺寸消息
type resizeMessage struct {
	Type string `json:"type"` // 消息类型（固定为 resize）
	Cols int    `json:"cols"` // 终端列数
	Rows int    `json:"rows"` // 终端行数
}

// wsUpgrader 终端升级器：鉴权由一次性票据承担，不再校验 Origin
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // #nosec G114 -- 票据一次性且 60s 过期
}

// ServeSSHTerminal 处理终端请求：核销票据 → 拨号 SSH → 登记会话 → 升级 WS → 泵接。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级成功后接管连接并返回 nil。
func ServeSSHTerminal(w http.ResponseWriter, r *http.Request) error {
	if err := RequireFeatureEnabled(); err != nil {
		return err
	}
	hostID, ticketCred, meta, err := ConsumeConnectTicket(r.URL.Query().Get(`ticket`))
	if err != nil {
		return err
	}
	cred, sessionIn, err := BastionHostTerminalContext(hostID, meta)
	if err != nil {
		return err
	}
	// 票据携带临时凭据（连接时手动输入）时优先使用，否则用托管凭据
	if ticketCred != nil {
		cred = ticketCred
	}
	client, err := Dial(cred)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()

	rows, cols := ptySizeFromQuery(r)
	if err := requestPTY(session, rows, cols); err != nil {
		return err
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err := session.Shell(); err != nil {
		return err
	}

	// 登记会话（落库 + 注册）：审计优先，登记失败则不提供终端
	live, err := SessionSvc.Open(sessionIn)
	if err != nil {
		return err
	}
	live.InitSize(cols, rows)
	startSessionRecorder(live, rows, cols)

	// 收尾：注销 + 关闭录制 + 回写数据库（任何退出路径都会执行）
	closed := &sessionCloseState{By: bastiondata.CloseByError}
	defer func() { _ = SessionSvc.Finish(live.SessionID, closed.By, closed.Err) }()

	ws, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		closed.mark(bastiondata.CloseBySelf)
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	idleStop := make(chan struct{})
	defer close(idleStop)
	go guardIdle(live, idleStop)

	runTerminalPumps(&terminalPumpParams{
		Req: r, WS: ws, Session: session, Stdin: stdin, Stdout: stdout, Live: live, Closed: closed,
	})
	return nil
}

// requestPTY 向远端申请 PTY。
func requestPTY(session *ssh.Session, rows, cols int) error {
	return session.RequestPty(terminalType, rows, cols, ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 115200,
		ssh.TTY_OP_OSPEED: 115200,
	})
}

// ptySizeFromQuery 从查询参数解析初始终端尺寸（缺省 80x24，越界回落默认值）
func ptySizeFromQuery(r *http.Request) (rows, cols int) {
	rows, cols = 24, 80
	if v, err := strconv.Atoi(r.URL.Query().Get(`rows`)); err == nil && v >= 2 && v <= 500 {
		rows = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get(`cols`)); err == nil && v >= 2 && v <= 500 {
		cols = v
	}
	return rows, cols
}
