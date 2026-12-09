// guacd_test.go 用假的 guacd（本地 TCP + 真实指令流）验证握手时序：
// select / size / image → args → connect（按 args 顺序）→ ready。
package desktop

import (
	"net"
	"strings"
	"testing"
	"time"
)

// TestDialGuacdHandshake 握手成功路径：校验上行指令顺序与参数值。
func TestDialGuacdHandshake(t *testing.T) {
	listener, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf(`监听失败: %v`, err)
	}
	defer func() { _ = listener.Close() }()

	received := make(chan []*Instruction, 1)
	go func() {
		conn, aerr := listener.Accept()
		if aerr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reader := newInstructionReader(conn)
		got := make([]*Instruction, 0, 4)
		for i := 0; i < 3; i++ {
			instruction, rerr := reader.Read()
			if rerr != nil {
				received <- got
				return
			}
			got = append(got, instruction)
		}
		// 服务端 args：首个参数是协议版本，其后为连接参数名（与真实 guacd 一致）
		_, _ = conn.Write(NewInstruction(`args`, `VERSION_1_5_0`, `hostname`, `port`, `password`).Encode())
		if instruction, rerr := reader.Read(); rerr == nil {
			got = append(got, instruction)
		}
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_, _ = conn.Write(NewInstruction(`ready`, `conn-uuid`).Encode())
		received <- got
	}()

	params := map[string]string{`hostname`: `127.0.0.1`, `port`: `5900`, `password`: `secret`}
	session, err := dialGuacd(listener.Addr().String(), clientInfo{Width: 1280, Height: 800, DPI: 96}, params)
	if err != nil {
		t.Fatalf(`握手失败: %v`, err)
	}
	defer func() { _ = session.Close() }()

	got := <-received
	if len(got) != 4 {
		t.Fatalf(`上行指令数 = %d, want 4（%v）`, len(got), got)
	}
	if strings.Compare(got[0].Opcode, `select`) != 0 || len(got[0].Args) != 1 || strings.Compare(got[0].Args[0], `vnc`) != 0 {
		t.Fatalf(`select 指令异常: %+v`, got[0])
	}
	if strings.Compare(got[1].Opcode, `size`) != 0 || strings.Compare(strings.Join(got[1].Args, `x`), `1280x800x96`) != 0 {
		t.Fatalf(`size 指令异常: %+v`, got[1])
	}
	if strings.Compare(got[2].Opcode, `image`) != 0 || len(got[2].Args) == 0 {
		t.Fatalf(`image 指令异常: %+v`, got[2])
	}
	if strings.Compare(got[3].Opcode, `connect`) != 0 {
		t.Fatalf(`最后一条握手指令应为 connect: %+v`, got[3])
	}
	// connect 首个值回显协议版本，其后才是按 args 顺序的参数值
	if strings.Compare(strings.Join(got[3].Args, `|`), `VERSION_1_5_0|127.0.0.1|5900|secret`) != 0 {
		t.Fatalf(`connect 参数 = %v, want [VERSION_1_5_0 127.0.0.1 5900 secret]`, got[3].Args)
	}
}

// TestDialGuacdErrorInstruction guacd 返回 error 时应把可读原因带出。
func TestDialGuacdErrorInstruction(t *testing.T) {
	listener, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf(`监听失败: %v`, err)
	}
	defer func() { _ = listener.Close() }()

	go func() {
		conn, aerr := listener.Accept()
		if aerr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reader := newInstructionReader(conn)
		_, _ = reader.Read() // 吃掉 select
		_, _ = conn.Write(NewInstruction(`error`, `519`, `VNC 认证失败`).Encode())
		// 继续读空：客户端可能仍在写 size/image，立刻关闭会让写端收到 RST，
		// 真实错误（VNC 认证失败）就被 write: connection reset by peer 覆盖掉。
		for {
			if _, rerr := reader.Read(); rerr != nil {
				return
			}
		}
	}()

	_, err = dialGuacd(listener.Addr().String(), clientInfo{Width: 1280, Height: 800, DPI: 96}, nil)
	if err == nil || !strings.Contains(err.Error(), `VNC 认证失败`) {
		t.Fatalf(`错误未透传: %v`, err)
	}
}

// TestAwaitFirstFrame 交互阶段的首帧判定（链路探测的判据核心）：
// nop 只是保活要跳过、error 要带原文、网关沉默按超时失败而不是挂死。
func TestAwaitFirstFrame(t *testing.T) {
	t.Run(`跳过 nop 后读到画面指令`, func(t *testing.T) {
		addr, _ := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
			_, _ = c.Write(NewInstruction(`nop`).Encode())
			_, _ = c.Write(NewInstruction(`size`, `0`, `1280`, `800`).Encode())
			_, _ = c.Write(NewInstruction(`blob`, `0`, `0`, `0`, `0`, `AAAA`).Encode())
		})
		session, err := dialGuacd(addr, clientInfo{Width: 1280, Height: 800, DPI: 96}, nil)
		if err != nil {
			t.Fatalf(`握手失败: %v`, err)
		}
		defer func() { _ = session.Close() }()
		if err := session.AwaitFirstFrame(time.Second); err != nil {
			t.Fatalf(`应读到首帧: %v`, err)
		}
	})

	t.Run(`size 控制指令不算首帧`, func(t *testing.T) {
		addr, _ := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
			_, _ = c.Write(NewInstruction(`size`, `0`, `1280`, `800`).Encode())
			_, _ = c.Write(NewInstruction(`error`, `519`, `Unable to connect to VNC server`).Encode())
		})
		session, err := dialGuacd(addr, clientInfo{Width: 1280, Height: 800, DPI: 96}, nil)
		if err != nil {
			t.Fatalf(`握手失败: %v`, err)
		}
		defer func() { _ = session.Close() }()
		err = session.AwaitFirstFrame(time.Second)
		if err == nil || !strings.Contains(err.Error(), `Unable to connect to VNC server`) {
			t.Fatalf(`size 不应掩盖后续 error: %v`, err)
		}
	})

	t.Run(`error 指令带出原文`, func(t *testing.T) {
		addr, _ := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
			_, _ = c.Write(NewInstruction(`error`, `519`, `Unable to connect to VNC server`).Encode())
		})
		session, err := dialGuacd(addr, clientInfo{Width: 1280, Height: 800, DPI: 96}, nil)
		if err != nil {
			t.Fatalf(`握手失败: %v`, err)
		}
		defer func() { _ = session.Close() }()
		err = session.AwaitFirstFrame(time.Second)
		if err == nil || !strings.Contains(err.Error(), `Unable to connect to VNC server`) {
			t.Fatalf(`错误未透传原文: %v`, err)
		}
	})

	t.Run(`沉默按超时失败`, func(t *testing.T) {
		// 保持连接但不写：服务端阻塞在读取上，直到客户端超时关闭。
		// 直接 return 会让 defer Close 抢先关连接，得到的会是 EOF 而不是超时。
		addr, _ := startFakeGuacd(t, func(c net.Conn, _ *instructionReader) {
			_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 1)
			_, _ = c.Read(buf)
		})
		session, err := dialGuacd(addr, clientInfo{Width: 1280, Height: 800, DPI: 96}, nil)
		if err != nil {
			t.Fatalf(`握手失败: %v`, err)
		}
		defer func() { _ = session.Close() }()
		err = session.AwaitFirstFrame(200 * time.Millisecond)
		if err == nil || !strings.Contains(err.Error(), `超时`) {
			t.Fatalf(`应报超时: %v`, err)
		}
	})
}

// TestVNCParams 连接参数拼装（键名与 guacd VNC 插件一致）。
func TestVNCParams(t *testing.T) {
	params := vncParams(`127.0.0.1:5900`, `secret`)
	want := map[string]string{
		`hostname`: `127.0.0.1`,
		`port`:     `5900`,
		`password`: `secret`,
		`security`: `any`,
		// x11vnc 不支持 SetDesktopSize，协商会让 guacd 断开内部 VNC 客户端
		`disable-display-resize`: `true`,
	}
	for key, value := range want {
		if strings.Compare(params[key], value) != 0 {
			t.Fatalf(`params[%q] = %q, want %q`, key, params[key], value)
		}
	}
}
