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
	"os"
	"os/exec"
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
	if strings.Compare(sessionType(opt.Display), sessionWayland) == 0 {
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
	if strings.Compare(vncState.password, ``) == 0 {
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

// RestartVNCWithPassword 用指定口令重启面板拉起的 x11vnc。
// password 为空时生成随机口令。外部 VNC 实例不受影响。
func RestartVNCWithPassword(password string) error {
	if strings.Compare(password, ``) == 0 {
		password = randomPassword()
	}
	vncState.mu.Lock()
	proc := vncState.proc
	vncState.password = password
	vncState.proc = nil
	vncState.mu.Unlock()
	stopVNCProcess(proc)
	_, _, err := ensureVNC(currentOptions())
	return err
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
