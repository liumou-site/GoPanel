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
	if got[0].Opcode != `select` || len(got[0].Args) != 1 || got[0].Args[0] != `vnc` {
		t.Fatalf(`select 指令异常: %+v`, got[0])
	}
	if got[1].Opcode != `size` || strings.Join(got[1].Args, `x`) != `1280x800x96` {
		t.Fatalf(`size 指令异常: %+v`, got[1])
	}
	if got[2].Opcode != `image` || len(got[2].Args) == 0 {
		t.Fatalf(`image 指令异常: %+v`, got[2])
	}
	if got[3].Opcode != `connect` {
		t.Fatalf(`最后一条握手指令应为 connect: %+v`, got[3])
	}
	// connect 首个值回显协议版本，其后才是按 args 顺序的参数值
	if strings.Join(got[3].Args, `|`) != `VERSION_1_5_0|127.0.0.1|5900|secret` {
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
		if params[key] != value {
			t.Fatalf(`params[%q] = %q, want %q`, key, params[key], value)
		}
	}
}
