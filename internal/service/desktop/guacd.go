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
}

// dialGuacd 连接 guacd 并完成握手，返回可直接泵接的会话。
// params 为连接参数（VNC 地址 / 口令等，全部由服务端拼装）。
func dialGuacd(addr string, info clientInfo, params map[string]string) (*guacdSession, error) {
	conn, err := net.DialTimeout(`tcp`, addr, guacdDialTimeout)
	if err != nil {
		return nil, fmt.Errorf(`连接远程桌面网关失败（%s）: %w`, addr, err)
	}
	session := &guacdSession{conn: conn, reader: newInstructionReader(conn)}
	if err := conn.SetDeadline(time.Now().Add(guacdHandshakeTimeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := session.handshake(info, params); err != nil {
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
	// args[0] 为协议版本（如 VERSION_1_1_0），其后才是连接参数名；
	// connect 只提供参数值，且顺序必须与 args 完全一致（缺失项用空串占位）。
	values := make([]string, 0, len(args.Args)-1)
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

// instructionErrorText 提取 error 指令的可读文本（最后一个参数为原因）。
func instructionErrorText(instruction *Instruction) string {
	if len(instruction.Args) == 0 {
		return `未知错误`
	}
	return instruction.Args[len(instruction.Args)-1]
}

// write 写入一条已编码指令。
func (s *guacdSession) write(data []byte) error {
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

// Close 关闭底层连接。
func (s *guacdSession) Close() error { return s.conn.Close() }

// vncParams 拼装 guacd 的 VNC 插件连接参数（键名与 guacd args 一致，
// 未出现在 args 中的键会被忽略，因此可安全地多传）。
func vncParams(addr, password string) map[string]string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = addr, `5900`
	}
	params := map[string]string{
		`hostname`:      host,
		`port`:          port,
		`password`:      password,
		`security`:      `any`,
		`color-depth`:   `32`,
		`read-only`:     `false`,
		`disable-copy`:  `false`,
		`disable-paste`: `false`,
	}
	return params
}
