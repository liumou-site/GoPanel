// bridge.go 浏览器 WebSocket ⇄ guacd 的协议桥。
//
// 与宿主机终端同样的三段式：核销一次性票据 → 准备后端资源（x11vnc + guacd 握手）
// → 升级 WS 后双向泵接。差异在于 guacd 侧是「指令流」：
//   - 上行：浏览器发来的文本帧本身就是完整指令（guacamole-common-js 负责编码），
//     直接原样写入 guacd，避免逐条重编码带来的 CPU 开销；
//   - 下行：guacd 的字节流可能与指令边界无关，必须按长度前缀切分成完整指令后
//     再写 WS 文本帧，否则多字节字符被截断会产生非法 UTF-8 并让浏览器断开。
//
// 握手指令（args / ready）不能下发：浏览器侧的 Guacamole.Client 没有对应分支。
package desktop

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	bridgeparams "cnb.cool/liumou178/GoPanel/internal/model/bridge"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
)

const (
	// desktopWriteWait 单次写超时（WS 与 guacd 共用）
	desktopWriteWait = 10 * time.Second
	// desktopPongWait WS 读超时（收到 pong 续期）；同时作为 guacd 读超时
	desktopPongWait = 60 * time.Second
	// desktopPingPeriod ping 周期（须小于 pongWait）
	desktopPingPeriod = 54 * time.Second
	// desktopMaxMessage 入站消息上限（键鼠事件与剪贴板分片都很小）
	desktopMaxMessage = 32 * 1024

	// 初始画布尺寸（浏览器可经查询参数覆盖，越界回落默认值）
	desktopDefaultWidth  = 1280
	desktopDefaultHeight = 800
	desktopDefaultDPI    = 96
	// 画布宽高夹取范围
	desktopMinSize = 640
	desktopMaxSize = 4096
	// DPI 夹取范围
	desktopMinDPI = 96
	desktopMaxDPI = 192
)

// desktopUpgrader WS 升级器：CheckOrigin 恒 true 的理由与宿主机终端一致
// （票据一次性 + 60 秒过期 + 来源 IP 白名单 + EntranceGuard 三层约束）。
// Subprotocols 声明 guacamole：客户端若协商子协议则回显，未协商时不写该头。
var desktopUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	Subprotocols:    []string{`guacamole`},
	CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // #nosec G114 -- 票据一次性且 60s 过期
}

// wsWriter 串行化单个 WS 连接的写操作（Gorilla 不允许并发写：
// 画面转发与保活 ping 是两个写来源）。
type wsWriter struct {
	mu sync.Mutex      // 写锁，串行化并发写
	ws *websocket.Conn // 底层连接
}

// writeText 写入一帧文本（Guacamole 指令）。
func (w *wsWriter) writeText(data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(desktopWriteWait))
	return w.ws.WriteMessage(websocket.TextMessage, data)
}

// writePing 写入保活帧。
func (w *wsWriter) writePing() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(desktopWriteWait))
	return w.ws.WriteMessage(websocket.PingMessage, nil)
}

// Serve 处理远程桌面请求：核销票据 → 准备 VNC → 握手 guacd → 升级 WS → 泵接。
// 升级前的失败以 error 返回（由调用方写 JSON 响应）；升级成功后接管连接并返回 nil。
func Serve(w http.ResponseWriter, r *http.Request) error {
	ticketInfo, err := consumeTicketInfo(r.URL.Query().Get(`ticket`))
	if err != nil {
		return err
	}
	opt := currentOptions()
	if err := preflight(opt); err != nil {
		return err
	}
	vncAddr, vncPassword, err := ensureVNC(opt)
	if err != nil {
		return err
	}
	// ⚠️ 交给 guacd 的地址是**它自己的视角**（guacd 在容器里时与面板不同 netns），
	// 拿宿主视角的 vnc_addr 会让它连不上采集端 —— 而所有端口探测仍然全绿。
	session, err := dialGuacd(opt.GuacdAddr, screenFromQuery(r), vncParams(opt.guacdVNCAddr(), vncPassword))
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()

	ws, err := desktopUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil // Upgrade 已自行写入 HTTP 错误响应
	}
	defer func() { _ = ws.Close() }()

	writer := &wsWriter{ws: ws}
	// 隧道内部帧：guacamole-common-js 收到首条指令就把 tunnel 置为 OPEN 并记录 uuid，
	// 在此之前它不会发送任何键鼠事件 —— 官方 Java 端点同样在建连后立即下发该帧。
	// 空 opcode 编码为 `0.`，客户端据此区分隧道内部消息（如 ping）与 guacd 指令。
	if err := writer.writeText(NewInstruction(``, sessionUUID()).Encode()); err != nil {
		return nil
	}
	recordDesktopSession(bridgeparams.RecordDesktopSessionParams{
		Request: r, UserID: ticketInfo.UserID,
		Message: `远程桌面会话建立（display ` + opt.Display + `）`,
		Status:  http.StatusSwitchingProtocols, Cost: 0,
	})
	diag := &pumpDiag{}
	logger.Info(`远程桌面会话建立`,
		zap.String(`remote`, r.RemoteAddr),
		zap.String(`display`, opt.Display),
		zap.String(`vnc`, vncAddr),
		zap.String(`vnc_view`, opt.guacdVNCAddr()),
		zap.String(`guacd`, opt.GuacdAddr))
	started := time.Now()

	guacdDone := pumpGuacdToWS(session, writer, diag)
	wsDone := pumpWSToGuacd(ws, session, diag)
	go keepAlive(writer)

	endedBy := `请求上下文取消`
	select {
	case <-wsDone:
		endedBy = `浏览器断开`
	case <-guacdDone:
		endedBy = `网关断开`
	case <-r.Context().Done():
	}
	// 结束日志必须带上「谁先断的 + 为什么」：只有 duration 时，画面不显示这种
	// 故障在服务端看起来与正常关闭完全一样（本次「四个指标全绿但没画面」的现场）。
	logger.Info(`远程桌面会话结束`,
		zap.String(`remote`, r.RemoteAddr),
		zap.Duration(`duration`, time.Since(started).Round(time.Second)),
		zap.String(`ended_by`, endedBy),
		zap.String(`last_opcode`, diag.lastOpcode()),
		zap.String(`guacd_error`, diag.guacdError()),
		zap.String(`ws_error`, diag.wsError()))
	recordDesktopSession(bridgeparams.RecordDesktopSessionParams{
		Request: r, UserID: ticketInfo.UserID,
		Message: `远程桌面会话结束（` + endedBy + `，` + time.Since(started).Round(time.Second).String() + `）`,
		Status:  http.StatusOK, Cost: time.Since(started),
	})
	// 组合识别：网关侧报错 + 「guacd 视角的采集地址还是回环」→ 八成是
	// guacd 跑在容器里（容器内的 127.0.0.1 指向容器自身）。卡片与票据错误
	// 里都会提示，但这条会话是已经建立过的，日志里同样要留下修法。
	if strings.Compare(diag.guacdError(), ``) != 0 && hostIsLoopback(opt.guacdVNCAddr()) {
		logger.Warn(`远程桌面链路疑似跨 netns：guacd 视角的采集地址是回环地址`,
			zap.String(`vnc_view`, opt.guacdVNCAddr()),
			zap.String(`guacd_error`, diag.guacdError()),
			zap.String(`fix`, linkHint(opt)))
	}
	return nil
}

// recordDesktopSession 把会话建立/断开写入操作审计（WS 路由本身不带登录态，
// 用户身份由签发票据时带入）。审计写入异步，不阻塞泵接。
func recordDesktopSession(p bridgeparams.RecordDesktopSessionParams) {
	r, userID, message, status, cost := p.Request, p.UserID, p.Message, p.Status, p.Cost
	operationlog.Svc().Record(operationlog.Entry{
		Category:  ngingdata.OperationCategoryWrite,
		Action:    ngingdata.OperationActionDesktopSession,
		UserID:    userID,
		Method:    r.Method,
		Path:      `/api/desktop/ws`,
		Status:    status,
		Message:   message,
		IP:        requestIP(r),
		UserAgent: r.UserAgent(),
		CostMs:    cost.Milliseconds(),
	})
}

// requestIP 取来源 IP（RemoteAddr 优先，解析失败时保留原值）。
func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// keepAlive 周期性发送 WS ping 保活。
func keepAlive(writer *wsWriter) {
	ticker := time.NewTicker(desktopPingPeriod)
	defer ticker.Stop()
	for range ticker.C {
		if err := writer.writePing(); err != nil {
			return
		}
	}
}

// screenFromQuery 解析浏览器声明的初始画布尺寸（越界回落默认值）。
func screenFromQuery(r *http.Request) clientInfo {
	query := r.URL.Query()
	info := clientInfo{Width: desktopDefaultWidth, Height: desktopDefaultHeight, DPI: desktopDefaultDPI}
	if v, err := strconv.Atoi(query.Get(`width`)); err == nil && v >= desktopMinSize && v <= desktopMaxSize {
		info.Width = v
	}
	if v, err := strconv.Atoi(query.Get(`height`)); err == nil && v >= desktopMinSize && v <= desktopMaxSize {
		info.Height = v
	}
	if v, err := strconv.Atoi(query.Get(`dpi`)); err == nil && v >= desktopMinDPI && v <= desktopMaxDPI {
		info.DPI = v
	}
	return info
}
