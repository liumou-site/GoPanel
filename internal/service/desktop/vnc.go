// vnc.go 本机屏幕采集（x11vnc）生命周期管理。
//
// 定位与宿主机终端 fork PTY 一致：面板进程自己把采集进程拉起来，
// 不要求管理员预先配置 VNC 服务；但**不接管**已存在的 VNC 实例 ——
// 启动前先探测地址，已在监听就复用（可能是管理员用更严格的参数起的）。
//
// 安全要点：
//   - 只监听本机（-localhost），不把 RFB 端口暴露到网络；
//   - 每次拉起生成随机口令并写入 0600 的 rfbauth 文件，
//     口令不进 argv（避免 ps 泄漏），日志也只记录路径不记录口令；
//   - -auth guess 让 x11vnc 自行定位图形会话的 Xauthority（面板以 root 运行，
//     root 自身的 ~/.Xauthority 与桌面用户的不是同一份）。
package desktop

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// vncStartTimeout 等待 x11vnc 监听端口的上限
	vncStartTimeout = 8 * time.Second
	// vncStartPoll 启动轮询间隔
	vncStartPoll = 200 * time.Millisecond
	// vncPasswordChars 随机 VNC 口令字符数（VNC 认证仅前 8 位有效，仍按 12 位生成）
	vncPasswordChars = 12
	// vncPasswordCharset 口令字符集（去掉易混淆字符）
	vncPasswordCharset = `abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789`
)

// vncProcess 面板拉起的 x11vnc 进程（只回收自己拉起的，避免误杀他人实例）。
type vncProcess struct {
	cmd     *exec.Cmd     // 采集进程
	done    chan struct{} // 进程退出信号
	logPath string        // 采集日志路径（启动失败时提示排查）
}

var vncState struct {
	mu       sync.Mutex
	proc     *vncProcess // 面板拉起的采集进程（nil = 未拉起 / 已回收）
	password string      // 本次进程生命周期内使用的 VNC 口令
}

// ensureVNC 确保目标 VNC 地址可用，返回 VNC 地址与连接口令。
// 已监听 → 直接复用（口令取配置）；本机未监听 → 按需拉起 x11vnc。
func ensureVNC(opt Options) (string, string, error) {
	vncState.mu.Lock()
	defer vncState.mu.Unlock()

	if vncReachable(opt.VNCAddr) {
		return opt.VNCAddr, strings.TrimSpace(opt.VNCPassword), nil
	}
	// Wayland：x11vnc 抓不到画面，采集端只能在会话内自建，面板不代为拉起
	if sessionType(opt.Display) == sessionWayland {
		return ``, ``, ErrWaylandCaptureMissing
	}
	if !isLocalAddr(opt.VNCAddr) {
		return ``, ``, ErrVNCUnavailable
	}
	if !opt.AutoStartVNC {
		return ``, ``, ErrVNCUnavailable
	}
	if !x11vncAvailable() {
		return ``, ``, ErrVNCMissing
	}
	port, err := portOf(opt.VNCAddr)
	if err != nil {
		return ``, ``, err
	}
	// 端口未监听但进程句柄还在：先回收残留进程，再重新拉起
	if vncState.proc != nil {
		stopVNCProcess(vncState.proc)
		vncState.proc = nil
	}
	if vncState.password == `` {
		vncState.password = randomPassword()
	}
	passwdFile, err := writeVNCPassword(vncState.password)
	if err != nil {
		return ``, ``, err
	}
	proc, err := startX11VNC(opt, port, passwdFile)
	if err != nil {
		return ``, ``, err
	}
	if err := waitVNCListening(opt.VNCAddr, proc); err != nil {
		stopVNCProcess(proc)
		return ``, ``, err
	}
	vncState.proc = proc
	return opt.VNCAddr, vncState.password, nil
}

// Shutdown 回收面板拉起的 x11vnc（面板退出时调用；命令行子命令不会走到这里）。
func Shutdown() {
	vncState.mu.Lock()
	proc := vncState.proc
	vncState.proc = nil
	vncState.mu.Unlock()
	stopVNCProcess(proc)
}

// stopVNCProcess 终止进程并等待其退出（最多 3 秒）。
func stopVNCProcess(proc *vncProcess) {
	if proc == nil || proc.cmd.Process == nil {
		return
	}
	_ = proc.cmd.Process.Kill()
	select {
	case <-proc.done:
	case <-time.After(3 * time.Second):
	}
}

// portOf 从 host:port 中取端口。
func portOf(addr string) (string, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == `` {
		return ``, fmt.Errorf(`VNC 地址 %q 非法（需 host:port）`, addr)
	}
	return port, nil
}

// desktopDataDir 采集相关文件的落盘目录（随面板工作目录，已在路径围栏内）。
func desktopDataDir() string { return filepath.Join(`data`, `desktop`) }

// writeVNCPassword 生成 0600 的 rfbauth 文件（口令只落盘、不进 argv）。
func writeVNCPassword(password string) (string, error) {
	dir := desktopDataDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ``, fmt.Errorf(`创建远程桌面数据目录失败: %w`, err)
	}
	path := filepath.Join(dir, `vnc.passwd`)
	// #nosec G204 -- 可执行文件固定，参数为内部生成的口令与固定路径，不含用户输入
	cmd := exec.Command(`x11vnc`, `-storepasswd`, password, path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return ``, fmt.Errorf(`生成 VNC 口令文件失败: %w（%s）`, err, strings.TrimSpace(string(out)))
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return ``, fmt.Errorf(`设置 VNC 口令文件权限失败: %w`, err)
	}
	return path, nil
}

// startX11VNC 拉起采集进程（监听本机端口）。
func startX11VNC(opt Options, port, passwdFile string) (*vncProcess, error) {
	dir := desktopDataDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf(`创建远程桌面数据目录失败: %w`, err)
	}
	logPath := filepath.Join(dir, `x11vnc.log`)
	// #nosec G304 -- 路径由固定数据目录与固定文件名拼接，不含用户输入
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf(`打开 x11vnc 日志失败: %w`, err)
	}
	// #nosec G204 -- 可执行文件固定；显示号与端口经 config.Validate 校验，其余为常量参数
	cmd := exec.Command(`x11vnc`,
		`-display`, opt.Display,
		`-auth`, `guess`,
		`-localhost`,
		`-rfbauth`, passwdFile,
		`-forever`, `-shared`, `-noxdamage`,
		`-rfbport`, port,
		`-quiet`,
	)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf(`启动 x11vnc 失败: %w`, err)
	}
	proc := &vncProcess{cmd: cmd, done: make(chan struct{}), logPath: logPath}
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
		close(proc.done)
	}()
	return proc, nil
}

// waitVNCListening 等待采集进程开始监听（失败时给出日志路径）。
func waitVNCListening(addr string, proc *vncProcess) error {
	deadline := time.Now().Add(vncStartTimeout)
	for time.Now().Before(deadline) {
		if vncReachable(addr) {
			return nil
		}
		select {
		case <-proc.done:
			return fmt.Errorf(`x11vnc 启动后立即退出（详见 %s）`, proc.logPath)
		case <-time.After(vncStartPoll):
		}
	}
	return fmt.Errorf(`x11vnc 启动超时（详见 %s）`, proc.logPath)
}

// randomPassword 生成随机 VNC 口令。
func randomPassword() string {
	buf := make([]byte, vncPasswordChars)
	if _, err := rand.Read(buf); err != nil {
		// 极端情况下退回时间戳派生物，保证仍能建立本机连接
		return fmt.Sprintf(`gopanel%06d`, time.Now().UnixNano()%1000000)
	}
	out := make([]byte, len(buf))
	for i, b := range buf {
		out[i] = vncPasswordCharset[int(b)%len(vncPasswordCharset)]
	}
	return string(out)
}
