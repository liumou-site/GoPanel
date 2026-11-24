// guacd.go 远程桌面网关（guacd）拨号与握手。
//
// 为什么握手必须在这里完成：guacamole-common-js 的 Guacamole.Client 只负责
// 交互阶段（绘图 / 输入 / 剪贴板），它没有 select / args / ready 的处理分支；
// 若把 guacd 的握手指令直接转发给浏览器，客户端会静默丢弃或报协议错误。
//
// 握手时序（Guacamole 1.5.0+ 协议）：
//
//	客户端 → guacd: select,vnc  /  size,W,H,DPI  /  image,image/png,image/jpeg
//	guacd → 客户端: args,<版本>,<参数名...>
//	客户端 → guacd: connect,<按 args 顺序的参数值...>（最后一条握手指令）
//	guacd → 客户端: ready,<连接ID>
//
// 版本说明：connect 式握手自 guacd 1.5.0 起提供，更早版本的
// 「参数名即指令名」式握手不再兼容（preflight 会拦截低版本并给出升级提示）。
package desktop

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// guacdDialTimeout 建连超时
	guacdDialTimeout = 5 * time.Second
	// guacdHandshakeTimeout 握手总超时（建连到 ready）
	guacdHandshakeTimeout = 10 * time.Second
	// guacdProtocol 目标协议插件（转发本机 X11 桌面走 VNC）
	guacdProtocol = `vnc`
	// guacdImageMimetypes 声明的图像格式（guacd 默认假设 png/jpeg 可用）
	guacdImageMimetypes = `image/png`
)

// clientInfo 握手阶段声明的客户端显示信息。
type clientInfo struct {
	Width  int // 初始画布宽
	Height int // 初始画布高
	DPI    int // 分辨率
}

// guacdSession 一条已握手的 guacd 连接。
type guacdSession struct {
	conn   net.Conn           // 底层 TCP 连接（握手后进入交互阶段）
	reader *instructionReader // 指令读取器（跨分块）
	// mu 串行化写操作（2026-11-06 起 pumpGuacdToWS 也要回写 nop 应答，
	// 与 pumpWSToGuacd 的浏览器指令转发成为两个写来源；并发写裸 TCP 会
	// 交叉拼坏指令流）
	mu sync.Mutex
}

// guacdDialParams 拨号与握手的入参（超时单独成字段：链路探测必须比正式连接更急）。
type guacdDialParams struct {
	Addr             string
	DialTimeout      time.Duration
	HandshakeTimeout time.Duration
	Info             clientInfo
	Params           map[string]string
}

// dialGuacd 连接 guacd 并完成握手，返回可直接泵接的会话。
// params 为连接参数（VNC 地址 / 口令等，全部由服务端拼装）。
func dialGuacd(addr string, info clientInfo, params map[string]string) (*guacdSession, error) {
	return dialGuacdWith(guacdDialParams{
		Addr:             addr,
		DialTimeout:      guacdDialTimeout,
		HandshakeTimeout: guacdHandshakeTimeout,
		Info:             info,
		Params:           params,
	})
}

// dialGuacdWith 按指定超时建连并握手。
//
// 为什么要有超时入参：链路探测跑在 HTTP 请求里（/desktop/status 与签票），
// 网关接受了 TCP 却不回握手的现场必须尽快有结论 —— 用正式连接的 10 秒
// 握手预算会让页面转圈十秒，比不给探测更糟。
func dialGuacdWith(p guacdDialParams) (*guacdSession, error) {
	conn, err := net.DialTimeout(`tcp`, p.Addr, p.DialTimeout)
	if err != nil {
		return nil, fmt.Errorf(`连接远程桌面网关失败（%s）: %w`, p.Addr, err)
	}
	session := &guacdSession{conn: conn, reader: newInstructionReader(conn)}
	if err := conn.SetDeadline(time.Now().Add(p.HandshakeTimeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := session.handshake(p.Info, p.Params); err != nil {
		_ = conn.Close()
		return nil, err
	}
	// 握手完成后清除整体超时：交互阶段由每次读写的独立超时兜底
	if err := conn.SetDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return session, nil
}

// handshake 完成 select → args → connect → ready 握手。
func (s *guacdSession) handshake(info clientInfo, params map[string]string) error {
	// 客户端握手指令：select 必须第一条，connect 必须最后一条，
	// 其余（size / image）顺序任意；timezone / audio 等可选，桌面场景不需要。
	steps := []*Instruction{
		NewInstruction(`select`, guacdProtocol),
		NewInstruction(`size`, strconv.Itoa(info.Width), strconv.Itoa(info.Height), strconv.Itoa(info.DPI)),
		NewInstruction(`image`, guacdImageMimetypes),
	}
	for _, instruction := range steps {
		if err := s.write(instruction.Encode()); err != nil {
			return fmt.Errorf(`发送握手指令 %s 失败: %w`, instruction.Opcode, err)
		}
	}
	args, err := s.await(`args`)
	if err != nil {
		return err
	}
	if len(args.Args) == 0 {
		return errors.New(`远程桌面网关握手异常：args 未包含任何参数名`)
	}
	// args[0] 为协议版本（如 VERSION_1_5_0），其后才是连接参数名。
	// connect 必须**把版本作为首个值回显**，再按 args 顺序提供各参数值
	// （缺失项用空串占位）——这一点在 guacd 源码里是硬校验：
	// libguac/user-handshake.c 先 send_ready、再校验 parser->argc == num_args+1，
	// 少的正是这个版本槽位；漏掉时表现极具迷惑性：ready 照常收到、
	// 参数校验失败只写 guacd 日志，客户端侧则是画面永远不出现。
	values := make([]string, 0, len(args.Args))
	values = append(values, args.Args[0])
	for _, name := range args.Args[1:] {
		values = append(values, params[name])
	}
	if err := s.write(NewInstruction(`connect`, values...).Encode()); err != nil {
		return fmt.Errorf(`发送连接参数失败: %w`, err)
	}
	if _, err := s.await(`ready`); err != nil {
		return err
	}
	return nil
}

// await 阻塞等待指定指令，期间忽略 nop、遇到 error 立即失败。
func (s *guacdSession) await(opcode string) (*Instruction, error) {
	for {
		instruction, err := s.reader.Read()
		if err != nil {
			return nil, fmt.Errorf(`读取远程桌面网关指令失败: %w`, err)
		}
		switch instruction.Opcode {
		case opcode:
			return instruction, nil
		case `error`:
			return nil, errors.New(`远程桌面网关返回错误: ` + instructionErrorText(instruction))
		case `nop`:
			continue
		default:
			// 握手阶段的其它指令（如协议版本通知）与桌面画面无关，忽略
			continue
		}
	}
}

// instructionErrorText 提取 error 指令的可读文本。
//
// guacd 的 error 指令是 error,<message>,<code>：message 是原因、code 是 Guacamole
// 状态码（519 这类）。早期实现取「最后一个参数」当原因，恰好取到的是数字码、
// 把真正的 message 丢了 —— guacd 对「口令错 / 连不上」都只回 "Aborted. See logs."519，
// 再丢 message 页面就只剩一个孤零零的 519。现在 message 与 code 都呈现。
func instructionErrorText(instruction *Instruction) string {
	args := instruction.Args
	if len(args) == 0 {
		return `未知错误`
	}
	last := args[len(args)-1]
	if len(args) >= 2 {
		if _, err := strconv.Atoi(last); err == nil {
			return strings.Join(args[:len(args)-1], ` `) + `（` + last + `）`
		}
	}
	return strings.Join(args, ` `)
}

// write 写入一条已编码指令。
func (s *guacdSession) write(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.conn.SetWriteDeadline(time.Now().Add(desktopWriteWait)); err != nil {
		return err
	}
	_, err := s.conn.Write(data)
	return err
}

// writeRaw 原样转发浏览器发来的指令数据（浏览器侧已是完整指令）。
func (s *guacdSession) writeRaw(data []byte) error { return s.write(data) }

// Read 读取下一条指令（交互阶段泵接用）。
//
// 这里**不设读超时**：桌面静止时 guacd 可能长时间不发指令，加超时会把空闲会话误判为断线。
// 会话存活由 WS 侧的 ping/pong 判定；连接结束时调用方 Close 会解除阻塞。
func (s *guacdSession) Read() (*Instruction, error) {
	return s.reader.Read()
}

// AwaitFirstFrame 在交互阶段等待第一条「会画东西」的指令，用于链路探测（link.go）。
//
// 为什么不能拿「握手成功」当画面可用：guacd 的 ready 在参数校验之前就发了，
// VNC 连不上 / 口令不对同样能走到这一步 —— 真正的结论要它随后发来的是绘图
// 指令还是 error。nop 是纯保活，跳过；size / cursor / sync 等控制指令也不能
// 当首帧，否则会掩盖稍后到达的认证失败。
//
// 只在探测里用：会话用完即 Close，所以这里的读超时不会影响正常泵接。
func (s *guacdSession) AwaitFirstFrame(timeout time.Duration) error {
	if err := s.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	defer func() { _ = s.conn.SetReadDeadline(time.Time{}) }()
	for {
		instruction, err := s.reader.Read()
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return fmt.Errorf(`等待首帧超时（%s）：网关未返回任何画面指令`, timeout)
			}
			return fmt.Errorf(`读取首帧失败: %w`, err)
		}
		switch instruction.Opcode {
		case `nop`:
			continue
		case `error`:
			return fmt.Errorf(`远程桌面网关返回错误: %s`, instructionErrorText(instruction))
		case `blob`, `img`, `png`, `jpeg`, `webp`:
			// 只有真正的画面数据才算首帧；size / cursor / sync 等是控制指令，
			// 它们可能先于 VNC 认证失败出现，不能作为「画面可用」的证据。
			return nil
		default:
			continue
		}
	}
}

// Close 关闭底层连接。
func (s *guacdSession) Close() error { return s.conn.Close() }

// vncParams 拼装 guacd 的 VNC 插件连接参数（键名与 guacd args 一致，
// 未出现在 args 中的键会被忽略，因此可安全地多传）。
//
// ⚠️ addr 必须是 **guacd 视角**可达的地址（Options.guacdVNCAddr()），
// 不是面板自己探测用的 VNCAddr。guacd 在 docker 容器里时，容器内的
// 127.0.0.1 指向容器自身 —— 传宿主视角的回环地址必然连不上，而面板侧的
// 端口探测仍然全绿（这正是「四个指标都绿但画面出不来」的成因）。
func vncParams(addr, password string) map[string]string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = addr, `5900`
	}
	params := map[string]string{
		`hostname`:    host,
		`port`:        port,
		`password`:    password,
		`security`:    `any`,
		`color-depth`: `32`,
		`read-only`:   `false`,
		// 必须关闭远端显示尺寸协商：guacd 1.6 的 VNC 插件在用户加入（或客户端
		// 发 size）时会向 VNC 端发 SetDesktopSize，x11vnc 不支持该扩展，
		// libvncclient 收到错误帧后直接断开内部 VNC 客户端 —— 现象就是画面
		// 永远停在黑屏、guacd 日志里只有 "Error handling message from VNC server"。
		// 面板的画面适配是浏览器端等比缩放（留黑边、不拉伸），本就不需要改远端分辨率。
		`disable-display-resize`: `true`,
		`disable-copy`:           `false`,
		`disable-paste`:          `false`,
	}
	return params
}
