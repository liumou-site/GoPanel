package lxcapi

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// newTestClient 连接适配桥测试服务的真实 moby 客户端（走完整 Docker API 协议）。
func newTestClient(t *testing.T, srv *httptest.Server) *client.Client {
	t.Helper()
	cli, err := client.NewClientWithOpts(
		client.WithHost(`tcp://`+srv.Listener.Addr().String()),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cli.Close() })
	return cli
}

// requirePTY 跳过依赖宿主机伪终端的用例：精简容器 / 沙箱环境可能没有 /dev/ptmx，
// 这不是适配桥的缺陷，无法在这里构造 TTY 会话。
func requirePTY(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(`/dev/ptmx`); err != nil {
		t.Skip(`当前环境没有 /dev/ptmx，跳过 TTY exec 用例`)
	}
}

// TestLXCExecTTYOverHijack 用真实 moby 客户端走完整 exec attach：
// 校验 hijack 的 101 升级握手（客户端严格校验 101）与 pty 桥接输出。
func TestLXCExecTTYOverHijack(t *testing.T) {
	requirePTY(t)
	setupFakeLXC(t)
	srv := httptest.NewServer(http.HandlerFunc(handle))
	t.Cleanup(srv.Close)
	cli := newTestClient(t, srv)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	created, err := cli.ExecCreate(ctx, `alpha`, client.ExecCreateOptions{
		AttachStdin: true, AttachStdout: true, AttachStderr: true,
		TTY:         true,
		ConsoleSize: client.ConsoleSize{Height: 30, Width: 100},
		Cmd:         []string{`sh`},
	})
	if err != nil {
		t.Fatalf(`exec create: %v`, err)
	}
	attach, err := cli.ExecAttach(ctx, created.ID, client.ExecAttachOptions{
		TTY:         true,
		ConsoleSize: client.ConsoleSize{Height: 30, Width: 100},
	})
	if err != nil {
		t.Fatalf(`exec attach（101 握手）失败: %v`, err)
	}
	defer attach.Close()
	_ = attach.Conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 256)
	n, err := attach.Reader.Read(buf)
	if err != nil && err != io.EOF {
		t.Fatalf(`读取终端输出失败: %v`, err)
	}
	if !strings.Contains(string(buf[:n]), `hello-from-lxc`) {
		t.Fatalf(`终端输出不含 fake lxc-attach 内容: %q`, string(buf[:n]))
	}
	if _, err := cli.ExecResize(ctx, created.ID, client.ExecResizeOptions{Height: 40, Width: 120}); err != nil {
		t.Fatalf(`exec resize: %v`, err)
	}
}

// TestLXCExecNonTTYFrames 非 TTY exec 的输出必须是 Docker 8 字节多路复用帧，
// stdcopy.StdCopy 能完整拆出 stdout。
func TestLXCExecNonTTYFrames(t *testing.T) {
	setupFakeLXC(t)
	srv := httptest.NewServer(http.HandlerFunc(handle))
	t.Cleanup(srv.Close)
	cli := newTestClient(t, srv)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	created, err := cli.ExecCreate(ctx, `alpha`, client.ExecCreateOptions{
		AttachStdout: true, AttachStderr: true,
		TTY: false,
		Cmd: []string{`echo`, `hi`},
	})
	if err != nil {
		t.Fatalf(`exec create: %v`, err)
	}
	attach, err := cli.ExecAttach(ctx, created.ID, client.ExecAttachOptions{TTY: false})
	if err != nil {
		t.Fatalf(`exec attach 失败: %v`, err)
	}
	defer attach.Close()
	_ = attach.Conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var out, errOut bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, &errOut, attach.Reader); err != nil && err != io.EOF {
		t.Fatalf(`拆帧失败: %v`, err)
	}
	if !strings.Contains(out.String(), `hello-from-lxc`) {
		t.Fatalf(`stdout 帧内容不正确: %q`, out.String())
	}
}
