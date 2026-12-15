// terminal_session.go 数据库终端会话的两条通道：宿主机 PTY 与容器 exec。
//
// 两条通道对外都只暴露一个 io.ReadWriteCloser + resize 能力，WebSocket 泵接
// （terminal_ws.go）因此不必关心「进去的是本机还是容器里的客户端」。
package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"

	"github.com/creack/pty"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// 终端会话错误哨兵。
var (
	// ErrTerminalContainerNotRunning 本机容器未运行（终端进不去）
	ErrTerminalContainerNotRunning = errors.New(`实例容器未在运行，无法建立终端`)
	// ErrTerminalUnsupported 实例类型不支持终端
	ErrTerminalUnsupported = errors.New(`该数据库类型不支持终端`)
)

// terminalSession 一条已建立的数据库终端会话。
type terminalSession struct {
	io.ReadWriteCloser                          // 终端数据流（PTY 或容器 exec attach）
	Resize             func(terminalSize) error // 调整窗口尺寸（失败无碍，仅影响显示）
	cleanup            func()                   // 会话结束时的清理（删临时凭据文件等）
}

// Close 关闭会话并清理临时资源（幂等）。
func (s *terminalSession) Close() error {
	err := s.ReadWriteCloser.Close()
	if s.cleanup != nil {
		s.cleanup()
	}
	return err
}

// OpenTerminalSession 按实例来源建立终端会话。
func OpenTerminalSession(p *terminalParams, size terminalSize) (*terminalSession, error) {
	switch database.NormalizeType(p.Type) {
	case database.TypeMySQL, database.TypePostgresql, database.TypeRedis, database.TypeMongodb:
	default:
		return nil, ErrTerminalUnsupported
	}
	if strings.Compare(p.Container, ``) != 0 {
		return openContainerSession(p, size)
	}
	return openHostSession(p, size)
}

// hostCommand 宿主侧要执行的命令（客户端不可用时退化为交互 Shell）。
func hostCommand(p *terminalParams) (string, []string, []string) {
	if strings.Compare(p.CliPath, ``) == 0 {
		return p.ShellPath, []string{`-i`}, nil
	}
	return p.CliPath, p.CliArgs, p.CliEnv
}

// openHostSession 在宿主机 fork 一个 PTY 会话。
func openHostSession(p *terminalParams, size terminalSize) (*terminalSession, error) {
	name, args, env := hostCommand(p)
	if p.CliFile != nil {
		if err := writeCredFile(p.CliFile); err != nil {
			return nil, err
		}
	}
	// #nosec G204 -- name/args 来自面板自身的白名单客户端与实例连接参数（argv 直传，不经 shell）
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Env = append(cmd.Env, `TERM=xterm-256color`)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: ptyDim(size.Rows), Cols: ptyDim(size.Cols)})
	if err != nil {
		removeCredFile(p.CliFile)
		return nil, fmt.Errorf(`启动 %s 失败: %w`, name, err)
	}
	s := &terminalSession{
		ReadWriteCloser: f,
		Resize: func(sz terminalSize) error {
			return pty.Setsize(f, &pty.Winsize{Rows: ptyDim(sz.Rows), Cols: ptyDim(sz.Cols)})
		},
		cleanup: func() {
			removeCredFile(p.CliFile)
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_, _ = cmd.Process.Wait()
		},
	}
	return s, nil
}

// writeCredFile 落盘临时客户端凭据文件（0600，仅属主可读）。
func writeCredFile(f *cliConfigFile) error {
	if f == nil || strings.Compare(f.Path, ``) == 0 {
		return nil
	}
	if err := os.WriteFile(f.Path, []byte(f.Content), 0o600); err != nil {
		return fmt.Errorf(`写入客户端凭据文件失败: %w`, err)
	}
	return nil
}

// removeCredFile 删除临时客户端凭据文件（不存在/未落盘时静默）。
func removeCredFile(f *cliConfigFile) {
	if f == nil || strings.Compare(f.Path, ``) == 0 {
		return
	}
	_ = os.Remove(f.Path)
}

// containerEnv 容器内客户端的凭据环境变量（密码不经 argv）。
func containerEnv(p *terminalParams, pass string) []string {
	switch database.NormalizeType(p.Type) {
	case database.TypeMySQL:
		return []string{`MYSQL_PWD=` + pass}
	case database.TypePostgresql:
		if strings.Compare(pass, ``) == 0 {
			return nil
		}
		return []string{`PGPASSWORD=` + pass}
	case database.TypeRedis:
		if strings.Compare(pass, ``) == 0 {
			return nil
		}
		return []string{`REDISCLI_AUTH=` + pass}
	default:
		return nil
	}
}

// openContainerSession 在实例容器内 exec 一个 TTY 客户端。
func openContainerSession(p *terminalParams, size terminalSize) (*terminalSession, error) {
	ctx := context.Background()
	dcli, err := newDockerClient(p.Container, p.Endpoint)
	if err != nil {
		return nil, err
	}
	info, err := dcli.ContainerInspect(ctx, p.Container, client.ContainerInspectOptions{})
	if err != nil {
		_ = dcli.Close()
		return nil, fmt.Errorf(`实例容器 %s 读取失败: %w`, p.Container, err)
	}
	if info.Container.State == nil || !info.Container.State.Running {
		_ = dcli.Close()
		return nil, ErrTerminalContainerNotRunning
	}
	return startContainerTerminal(dcli, p, size)
}

// startContainerTerminal 创建 exec 并 attach（失败时负责关闭 client）。
func startContainerTerminal(dcli *client.Client, p *terminalParams, size terminalSize) (*terminalSession, error) {
	ctx := context.Background()
	cmd, env := []string{p.shell()}, []string{`TERM=xterm-256color`}
	if strings.Compare(p.CliPath, ``) != 0 {
		cmd = append([]string{p.CliPath}, p.CliArgs...)
		env = append(env, containerEnv(p, p.Password)...)
	}
	execID, err := dcli.ExecCreate(ctx, p.Container, client.ExecCreateOptions{
		AttachStdin: true, AttachStdout: true, AttachStderr: true,
		TTY:         true,
		ConsoleSize: client.ConsoleSize{Height: size.Rows, Width: size.Cols},
		Env:         env,
		Cmd:         cmd,
	})
	if err != nil {
		_ = dcli.Close()
		return nil, errors.New(`创建容器终端失败: ` + err.Error())
	}
	attach, err := dcli.ExecAttach(ctx, execID.ID, client.ExecAttachOptions{
		TTY:         true,
		ConsoleSize: client.ConsoleSize{Height: size.Rows, Width: size.Cols},
	})
	if err != nil {
		_ = dcli.Close()
		return nil, errors.New(`连接容器终端失败: ` + err.Error())
	}
	// attach 的 Reader 是多路复用流；TTY 模式下只有 stdout 一路，仍需解复用
	pr, pw := io.Pipe()
	go func() {
		_, cerr := stdcopy.StdCopy(pw, pw, attach.Reader)
		_ = pw.CloseWithError(cerr)
	}()
	s := &terminalSession{
		ReadWriteCloser: &containerStream{Reader: pr, Writer: attach.Conn},
		Resize: func(sz terminalSize) error {
			_, rerr := dcli.ExecResize(ctx, execID.ID, client.ExecResizeOptions{
				Height: sz.Rows, Width: sz.Cols,
			})
			return rerr
		},
		cleanup: func() {
			attach.Close()
			_ = pr.Close()
			_ = dcli.Close()
		},
	}
	return s, nil
}

// containerStream 把 attach 的读端（解复用后）与写端拼成一条流。
type containerStream struct {
	io.Reader
	io.Writer
}

// Close 容器流的读端由会话 cleanup 关闭（attach 同样在那里关闭），
// 这里不再重复关闭，避免 pipe 与 hijack 连接被关两次。
func (c *containerStream) Close() error { return nil }

// ptyDim 把终端行列数钳到 pty 的 uint16 范围。
// 尺寸来自前端 WebSocket 消息，超出 uint16 的取值必须钳制而不是回绕，
// 否则会让 pty 窗口错乱（回绕后的行列数可能变成 0）。
func ptyDim(v uint) uint16 {
	if v == 0 {
		return 0
	}
	if v > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(v)
}
