//go:build e2e_chain

// e2e_chain_test.go 真实链路联调（需本机具备真实 guacd + x11vnc + X11 显示）。
//
//	go test -tags e2e_chain -run TestRealChain -v ./internal/service/desktop/
//
// 与单元测试的区别：不做任何 stub，全程走真实进程与真实协议：
//
//	面板 ensureVNC 拉起 x11vnc → 真实 RFB → 真实 guacd 1.6.0 → 真实 WS 客户端
package desktop

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// TestRealChain X11 全链路：状态自检 → 拉起 x11vnc → guacd 握手 → WS 泵接 → 画面指令。
func TestRealChain(t *testing.T) {
	origin := currentOptions()
	defer Configure(origin)
	defer Shutdown()

	Configure(Options{
		Enabled:      true,
		Display:      `:0`,
		VNCAddr:      `127.0.0.1:5901`,
		AutoStartVNC: true,
		GuacdAddr:    `127.0.0.1:4822`,
	})
	opt := currentOptions()

	status := Status()
	t.Logf("会话类型=%s 可用=%v", status.SessionType, status.Available)
	for _, check := range status.Checks {
		t.Logf("  [%s] %s：%s", check.Status, check.Label, check.Message)
	}
	if status.SessionType != sessionX11 {
		t.Fatalf(`会话类型 = %s，期望 x11`, status.SessionType)
	}
	if !status.Available {
		t.Fatalf(`自检不可用：%s`, status.Reason)
	}
	if err := preflight(opt); err != nil {
		t.Fatalf(`preflight = %v`, err)
	}

	// x11vnc 由面板拉起（真实进程 + 真实随机口令文件）
	addr, password, err := ensureVNC(opt)
	if err != nil {
		t.Fatalf(`ensureVNC = %v`, err)
	}
	if password == `` || len(password) != vncPasswordChars {
		t.Fatalf(`口令异常: %q`, password)
	}
	t.Logf("x11vnc 已就绪：%s（口令长度 %d）", addr, len(password))
	if _, statErr := os.Stat(vncPIDFile()); statErr != nil {
		t.Fatalf(`拉起后应写 PID 文件: %v`, statErr)
	}

	// 复用路径：第二次调用不应重复拉起
	if again, _, err := ensureVNC(opt); err != nil || again != addr {
		t.Fatalf(`重复 ensureVNC 异常: %q %v`, again, err)
	}

	// 真实 guacd 握手 + 读取若干条交互指令（证明 RFB 画面已进入协议流）
	session, err := dialGuacd(opt.GuacdAddr, clientInfo{Width: 1280, Height: 800, DPI: 96},
		vncParams(addr, password))
	if err != nil {
		t.Fatalf(`dialGuacd = %v`, err)
	}
	defer func() { _ = session.Close() }()

	opcodes := map[string]int{}
	deadline := time.Now().Add(8 * time.Second)
	for i := 0; i < 40 && time.Now().Before(deadline); i++ {
		_ = session.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		instruction, err := session.Read()
		if err != nil {
			t.Fatalf(`读指令失败: %v`, err)
		}
		opcodes[instruction.Opcode]++
	}
	_ = session.conn.SetReadDeadline(time.Time{})
	t.Logf("guacd 指令样本: size=%d img=%d png=%d blob=%d sync=%d cursor=%d",
		opcodes[`size`], opcodes[`img`], opcodes[`png`], opcodes[`blob`], opcodes[`sync`], opcodes[`cursor`])
	if opcodes[`size`] == 0 {
		t.Fatal(`未收到 size 指令，画面链路未建立`)
	}
	if opcodes[`img`]+opcodes[`png`]+opcodes[`blob`]+opcodes[`sync`] == 0 {
		t.Fatal(`未收到任何画面指令（img/png/blob/sync），VNC 画面未送达`)
	}
}

// TestRealWSBridge 真实 WS 桥：签票 → 升级 → 首帧 uuid → 画面指令 → 上行键鼠可写。
func TestRealWSBridge(t *testing.T) {
	origin := currentOptions()
	defer Configure(origin)
	defer Shutdown()

	Configure(Options{
		Enabled:      true,
		Display:      `:0`,
		VNCAddr:      `127.0.0.1:5901`,
		AutoStartVNC: true,
		GuacdAddr:    `127.0.0.1:4822`,
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := Serve(w, r); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	}))
	defer server.Close()

	ticket, expiresIn, err := IssueTicket()
	if err != nil || ticket == `` || expiresIn <= 0 {
		t.Fatalf(`签发失败: %q %d %v`, ticket, expiresIn, err)
	}
	wsURL := strings.Replace(server.URL, `http`, `ws`, 1) + `/ws?ticket=` + url.QueryEscape(ticket)
	dialer := websocket.Dialer{Subprotocols: []string{`guacamole`}, HandshakeTimeout: 5 * time.Second}
	conn, resp, err := dialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf(`WS 建连失败: %v`, err)
	}
	defer func() { _ = conn.Close() }()
	if got := resp.Header.Get(`Sec-WebSocket-Protocol`); got != `guacamole` {
		t.Fatalf(`子协议 = %q，期望 guacamole`, got)
	}

	first, err := readText(conn, 5*time.Second)
	if err != nil {
		t.Fatalf(`首帧读取失败: %v`, err)
	}
	if !strings.HasPrefix(first, `0.,`) || !strings.HasSuffix(first, `;`) {
		t.Fatalf(`首帧应为隧道 uuid，实际 %q`, first)
	}
	t.Logf("首帧（隧道 uuid）: %s", first)

	// 浏览器侧会响应 guacd 的 sync（guacamole-common 在 sync 处理器里回写同值），
	// 主动发一条 sync 让 guacd 确认对端在线
	if err := conn.WriteMessage(websocket.TextMessage, NewInstruction(`sync`, `1`).Encode()); err != nil {
		t.Fatalf(`发送 sync 失败: %v`, err)
	}

	// 注意：这里刻意**不**发送 size —— 若在 ready 后声明画布尺寸，guacd 的
	// user size handler 会向 VNC 端发起显示尺寸协商，x11vnc 不支持该扩展，
	// 渲染线程随即停摆（实测：发 size 后一条画面指令都不再下发）。
	// 前端 useGuacamole.ts 同样不调用 client.sendSize，按显示缩放即可。

	// 下行：接收画面指令（浏览器侧靠这些指令绘制画布）
	seen := map[string]int{}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		frame, err := readText(conn, 4*time.Second)
		if err != nil {
			t.Logf("下行读取终止: %v（已收 size=%d blob=%d）", err, seen[`size`], seen[`blob`])
			break
		}
		opcode := opcodeOf(frame)
		seen[opcode]++
		if (seen[`blob`]+seen[`png`]+seen[`img`] > 0) && seen[`size`] > 0 {
			break
		}
	}
	t.Logf("WS 下行指令: size=%d img=%d png=%d blob=%d sync=%d cursor=%d",
		seen[`size`], seen[`img`], seen[`png`], seen[`blob`], seen[`sync`], seen[`cursor`])
	if seen[`size`] == 0 {
		t.Fatal(`WS 未收到 size 指令`)
	}
	if seen[`blob`]+seen[`png`]+seen[`img`]+seen[`sync`] == 0 {
		t.Fatal(`WS 未收到任何画面指令`)
	}

	// 上行：按 guacamole-common 的真实编码发一条鼠标指令（命名 opcode）
	mouse := NewInstruction(`mouse`, `100`, `100`, `0`).Encode()
	if err := conn.WriteMessage(websocket.TextMessage, mouse); err != nil {
		t.Fatalf(`上行键鼠失败: %v`, err)
	}
	// 发送后连接仍应存活（guacd 未因非法指令断开）
	if _, err := readText(conn, 4*time.Second); err != nil {
		t.Fatalf(`上行键鼠后连接异常: %v`, err)
	}

	// 一次性票据：同票再连必须被拒
	if _, _, err := dialer.Dial(wsURL, nil); err == nil {
		t.Fatal(`同一票据二次建连应被拒绝`)
	}
}

// TestWaylandBranch 模拟 Wayland 会话：判定、自检降级为 warn、建连短路到明确错误。
func TestWaylandBranch(t *testing.T) {
	origin := currentOptions()
	defer Configure(origin)
	defer Shutdown()

	// 造一个真实的 Wayland socket（跳过 .lock 逻辑即依赖它必须是 socket）
	if err := os.MkdirAll(`/run/user/0`, 0o755); err != nil {
		t.Fatalf(`创建 /run/user/0 失败: %v`, err)
	}
	socketPath := `/run/user/0/wayland-e2e`
	_ = os.Remove(socketPath)
	listener, err := net.Listen(`unix`, socketPath)
	if err != nil {
		t.Fatalf(`创建 Wayland socket 失败: %v`, err)
	}
	defer func() { _ = listener.Close(); _ = os.Remove(socketPath) }()

	Configure(Options{
		Enabled:      true,
		Display:      `:99`, // 不存在的 X11 显示
		VNCAddr:      `127.0.0.1:5998`,
		AutoStartVNC: true, // 即使打开也不应尝试拉起 x11vnc
		GuacdAddr:    `127.0.0.1:4822`,
	})
	opt := currentOptions()

	if got := sessionType(opt.Display); got != sessionWayland {
		t.Fatalf(`sessionType = %s，期望 wayland`, got)
	}
	status := Status()
	t.Logf("Wayland 自检：可用=%v 原因=%s", status.Available, status.Reason)
	for _, check := range status.Checks {
		t.Logf("  [%s] %s：%s", check.Status, check.Label, check.Message)
		if check.Key == `display` {
			if check.Status != checkStatusWarn {
				t.Fatalf(`Wayland 的桌面会话状态 = %s，期望 warn`, check.Status)
			}
			if !strings.Contains(check.Hint, `auto_start_vnc = false`) {
				t.Fatalf(`Wayland 提示缺少配置动作: %s`, check.Hint)
			}
		}
	}
	if err := preflight(opt); err != ErrWaylandCaptureMissing {
		t.Fatalf(`preflight = %v，期望 ErrWaylandCaptureMissing`, err)
	}
	if _, _, err := ensureVNC(opt); err != ErrWaylandCaptureMissing {
		t.Fatalf(`ensureVNC = %v，期望 ErrWaylandCaptureMissing`, err)
	}
	if vncState.proc != nil {
		t.Fatal(`Wayland 下不应拉起任何采集进程`)
	}
}

// TestRealGuacdViewAddr 双地址真实链路：面板视角是回环，guacd 视角是本机另一块网卡。
//
// 这条覆盖容器化 guacd 的真实形状（guacd 与面板不同 netns，只能经宿主网卡访问）：
// 面板拉起的 x11vnc 必须只绑那块网卡、不再监听回环；guacd 用该地址仍能拿到首帧。
func TestRealGuacdViewAddr(t *testing.T) {
	origin := currentOptions()
	defer Configure(origin)
	defer Shutdown()

	host := localNonLoopbackIPv4(t)
	if host == `` {
		t.Skip(`本机没有非回环 IPv4 地址`)
	}
	viewAddr := net.JoinHostPort(host, `5902`)
	Configure(Options{
		Enabled:         true,
		Display:         `:0`,
		VNCAddr:         `127.0.0.1:5902`,
		VNCAddrForGuacd: viewAddr,
		AutoStartVNC:    true,
		GuacdAddr:       `127.0.0.1:4822`,
	})
	opt := currentOptions()

	addr, password, err := ensureVNC(opt)
	if err != nil {
		t.Fatalf(`ensureVNC = %v`, err)
	}
	if addr != viewAddr {
		t.Fatalf(`采集地址 = %q，期望 guacd 视角 %q`, addr, viewAddr)
	}
	if vncReachable(`127.0.0.1:5902`) {
		t.Fatal(`绑定指定网卡后不该再监听回环（vncProbeAddr 与 -listen 必须一致）`)
	}
	if !vncReachable(viewAddr) {
		t.Fatalf(`采集端未在 %s 上监听`, viewAddr)
	}

	session, err := dialGuacd(opt.GuacdAddr, clientInfo{Width: 1280, Height: 800, DPI: 96},
		vncParams(opt.guacdVNCAddr(), password))
	if err != nil {
		t.Fatalf(`dialGuacd = %v`, err)
	}
	defer func() { _ = session.Close() }()
	if err := session.AwaitFirstFrame(5 * time.Second); err != nil {
		t.Fatalf(`真实链路首帧失败: %v`, err)
	}

	invalidateLinkProbe()
	check := checkLink(opt, []desktopdata.Check{
		{Key: `guacd`, Status: checkStatusOK},
		{Key: `vnc`, Status: checkStatusOK},
	})
	if check.Status != checkStatusOK {
		t.Fatalf(`链路卡 = %s（%s / %s）`, check.Status, check.Message, check.Hint)
	}
}

// opcodeOf 解析一帧文本里的指令名（WS 帧是带长度前缀的完整指令）。
func opcodeOf(frame string) string {
	instruction, err := newInstructionReader(strings.NewReader(frame)).Read()
	if err != nil {
		return ``
	}
	return instruction.Opcode
}

// readText 读一帧文本（带超时）。
func readText(conn *websocket.Conn, timeout time.Duration) (string, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	_, data, err := conn.ReadMessage()
	return string(data), err
}
