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
//     root 自身的 ~/.Xauthority 与桌面用户的不是同一份）；
//   - 拉起后记录 PID 文件：面板被强杀会留下 x11vnc 孤儿进程，而它持有的是
//     上一进程的随机口令，直接复用必然认证失败（现象是黑屏）。重启后按 PID
//     文件识别并回收自家孤儿，只认记录在案的 PID，不碰管理员自建实例。
package desktop

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// ensureVNC 确保目标 VNC 地址可用，返回面板视角的采集地址与连接口令。
// 已监听且是本面板拉起的活进程 → 直接复用运行时口令；外部实例 → 用配置口令；
// 本机未监听 → 按需拉起 x11vnc。
//
// 探测地址取自 opt.vncProbeAddr()：配置了 vnc_addr_for_guacd 且它是本机非回环
// 网卡时，面板拉起的 x11vnc 只绑那块网卡（不再监听 127.0.0.1），此时继续按
// VNCAddr 探测会把「刚拉起的实例」判成没起来，于是每次都杀掉重建一遍。
func ensureVNC(opt Options) (string, string, error) {
	vncState.mu.Lock()
	defer vncState.mu.Unlock()

	probeAddr := opt.vncProbeAddr()
	// 已监听：先看内存里的进程句柄是否仍存活。面板自己拉起的 x11vnc 会用
	// 随机口令并写入 PID 文件，若每次连接都按 PID 文件回收，就会把正在服务
	// 其他会话的采集端杀掉。只有句柄为空（面板重启后）才允许按 PID 文件回收。
	if vncReachable(probeAddr) {
		if vncState.proc != nil && vncProcessAlive(vncState.proc) {
			return probeAddr, vncCredentialLocked(opt), nil
		}
		if !reclaimStaleVNC(probeAddr) {
			// 句柄已死亡但端口仍被外部实例占用：不能继续用旧随机口令。
			if vncState.proc != nil {
				vncState.proc = nil
				vncState.password = ``
			}
			return probeAddr, strings.TrimSpace(opt.VNCPassword), nil
		}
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
	if err := waitVNCListening(probeAddr, proc); err != nil {
		stopVNCProcess(proc)
		return ``, ``, err
	}
	vncState.proc = proc
	return probeAddr, vncState.password, nil
}

// Shutdown 回收面板拉起的 x11vnc（面板退出时调用；命令行子命令不会走到这里）。
func Shutdown() {
	vncState.mu.Lock()
	proc := vncState.proc
	vncState.proc = nil
	vncState.mu.Unlock()
	stopVNCProcess(proc)
}

// vncProcessAlive 判断进程句柄是否仍存活（done 关闭代表 Wait 已返回）。
func vncProcessAlive(proc *vncProcess) bool {
	if proc == nil {
		return false
	}
	select {
	case <-proc.done:
		return false
	default:
		return true
	}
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
	_ = os.Remove(vncPIDFile())
}

// vncPIDFile 面板拉起的采集进程 PID 文件（崩溃重启后据此回收遗留实例）。
func vncPIDFile() string { return filepath.Join(desktopDataDir(), `x11vnc.pid`) }

// writeVNCPID 记录采集进程 PID（0600，仅本机 root 可读）。
func writeVNCPID(pid int) error {
	dir := desktopDataDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(vncPIDFile(), []byte(strconv.Itoa(pid)), 0o600)
}

// reclaimStaleVNC 回收「上次面板进程遗留」的 x11vnc：只有 PID 文件记录、
// 且该 PID 的 cmdline 确实是 x11vnc、命令里带着目标端口时才动手，
// 因此不会误杀管理员自建的 VNC 服务。返回 true 表示已回收（端口应已释放）。
func reclaimStaleVNC(addr string) bool {
	pid, ok := staleVNCPID(addr)
	if !ok {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		_ = os.Remove(vncPIDFile())
		return false
	}
	if err := proc.Kill(); err != nil {
		// 进程已退出（僵尸/被回收）：PID 文件作废，继续走拉起流程
		_ = os.Remove(vncPIDFile())
		return true
	}
	deadline := time.Now().Add(vncStartTimeout)
	for time.Now().Before(deadline) {
		if !vncReachable(addr) {
			_ = os.Remove(vncPIDFile())
			return true
		}
		time.Sleep(vncStartPoll)
	}
	return false
}

// staleVNCPID 校验 PID 文件记录的进程确实是监听目标端口的 x11vnc。
func staleVNCPID(addr string) (int, bool) {
	raw, err := os.ReadFile(vncPIDFile())
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		_ = os.Remove(vncPIDFile())
		return 0, false
	}
	// #nosec G304 -- 路径由固定 /proc 前缀与整数 PID 拼接，不含用户输入
	cmdline, err := os.ReadFile(filepath.Join(`/proc`, strconv.Itoa(pid), `cmdline`))
	if err != nil {
		_ = os.Remove(vncPIDFile())
		return 0, false
	}
	args := strings.ReplaceAll(string(cmdline), "\x00", ` `)
	port, err := portOf(addr)
	if err != nil {
		return 0, false
	}
	if !strings.Contains(args, `x11vnc`) || !strings.Contains(args, `-rfbport`) || !strings.Contains(args, port) {
		return 0, false
	}
	return pid, true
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
	cmd := exec.Command(`x11vnc`, startX11VNCArgs(opt, port, passwdFile)...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf(`启动 x11vnc 失败: %w`, err)
	}
	proc := &vncProcess{cmd: cmd, done: make(chan struct{}), logPath: logPath}
	// PID 文件用于「面板被强杀后重启」时识别并回收自家遗留实例
	if pidErr := writeVNCPID(cmd.Process.Pid); pidErr != nil {
		_ = logFile.Close()
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf(`写入 VNC 进程 PID 文件失败: %w`, pidErr)
	}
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
