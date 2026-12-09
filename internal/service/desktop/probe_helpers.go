// probe_helpers.go 环境探测原语与建连前置校验。
//
// 这些函数只做「读」：探测端口是否可连、显示 socket 是否存在、读取 guacd 版本、
// 解析本机地址；不会拉起进程，也不修改配置。preflight 把它们串成
// 「不满足就带原因返回」的快速失败链路，避免签发票据/建立 WS 后才发现依赖缺失。
package desktop

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// 探测超时（本机端口探测，超时只影响自检耗时）。
const (
	probeDialTimeout = 800 * time.Millisecond
	guacdExecTimeout = 2 * time.Second
)

// X11 socket 目录（Linux 标准路径）。
const x11SocketDir = `/tmp/.X11-unix`

// preflight 建连前置校验：任一条件不满足直接返回可读错误（不发起任何进程/连接）。
func preflight(opt Options) error {
	switch {
	case !opt.Enabled:
		return ErrDisabled
	case strings.Compare(runtime.GOOS, `linux`) != 0:
		return ErrUnsupportedOS
	case os.Geteuid() != 0:
		return ErrNotRoot
	}
	session := sessionType(opt.Display)
	if strings.Compare(session, sessionNone) == 0 {
		return ErrDisplayUnavailable
	}
	probeAddr := opt.vncProbeAddr()
	if isLocalAddr(opt.VNCAddr) {
		if !vncReachable(probeAddr) {
			// Wayland 的采集端必须跑在图形会话内，面板无法代替拉起
			if strings.Compare(session, sessionWayland) == 0 {
				return ErrWaylandCaptureMissing
			}
			if !opt.AutoStartVNC {
				return ErrVNCUnavailable
			}
			if !x11vncAvailable() {
				return ErrVNCMissing
			}
		}
	} else if !vncReachable(probeAddr) {
		return ErrVNCUnavailable
	}
	if !guacdReachable(opt.GuacdAddr) {
		return ErrGuacdMissing
	}
	if version, known := guacdVersion(); known && !guacdVersionSupported(version) {
		return fmt.Errorf(`%w: 检测到 guacd %s`, ErrGuacdTooOld, version)
	}
	return nil
}

// displayAvailable 判断目标显示号的 X11 socket 是否存在。
func displayAvailable(display string) bool {
	path := displaySocketPath(display)
	if strings.Compare(path, ``) == 0 {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// displaySocketPath 由显示号推导 X11 socket 路径（仅支持本机 :N 形式）。
func displaySocketPath(display string) string {
	display = strings.TrimSpace(display)
	number := strings.TrimPrefix(display, `:`)
	if strings.Compare(number, display) == 0 || strings.Compare(number, ``) == 0 {
		return ``
	}
	if _, err := strconv.Atoi(number); err != nil {
		return ``
	}
	return filepath.Join(x11SocketDir, `X`+number)
}

// waylandDetected 判断宿主机是否存在 Wayland 会话。
// 环境变量只覆盖「面板自己就在图形会话里」的情况，服务方式运行时靠会话 socket 判定
// （socket 路径的解析见 waylandSocket，会跳过同目录的 .lock 文件）。
func waylandDetected() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(`XDG_SESSION_TYPE`)), `wayland`) {
		return true
	}
	if strings.Compare(strings.TrimSpace(os.Getenv(`WAYLAND_DISPLAY`)), ``) != 0 {
		return true
	}
	return strings.Compare(waylandSocket(), ``) != 0
}

// x11vncAvailable x11vnc 是否已安装。
func x11vncAvailable() bool {
	_, err := exec.LookPath(`x11vnc`)
	return err == nil
}

// guacdInstalled guacd 是否已安装（不论是否运行）。
func guacdInstalled() bool {
	_, err := exec.LookPath(`guacd`)
	return err == nil
}

// guacdReady guacd 是否就绪：宿主机二进制存在，或配置的网关地址已有监听。
//
// 「应用商店容器形态」的 guacd（推荐部署，见 docs/desktop.md「guacd 跑在容器里」）
// 宿主机上没有二进制，只有网关地址的监听 —— 状态卡片 checkGuacd 一直按可达性
// 判绿，任务层 stepEnsureGuacd 也放行该形态；快捷配置 plan 曾只认二进制
// （guacdInstalled），造成「检测卡片全绿、快捷配置仍显示待安装」的口径分裂。
// 三处统一走本判定。
func guacdReady(addr string) bool {
	return guacdInstalled() || guacdReachable(addr)
}

// guacdVersion 读取 guacd 版本（`guacd -v`）；解析失败时 known=false。
func guacdVersion() (version string, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), guacdExecTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, `guacd`, `-v`).CombinedOutput()
	if err != nil {
		return ``, false
	}
	match := guacdVersionPattern.FindStringSubmatch(string(out))
	if match == nil {
		return ``, false
	}
	return match[0], true
}

// guacdVersionPattern guacd 版本号格式（如 1.6.0）。
var guacdVersionPattern = regexp.MustCompile(`\d+\.\d+\.\d+`)

// guacdVersionSupported 判断版本是否支持新握手（≥ 1.5.0）。
func guacdVersionSupported(version string) bool {
	parts := strings.SplitN(version, `.`, 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	if major > 1 {
		return true
	}
	return major == 1 && minor >= 5
}

// vncReachable 判断 VNC 地址是否已可连接。
func vncReachable(addr string) bool { return tcpReachable(addr) }

// guacdReachable 判断 guacd 是否已可连接。
func guacdReachable(addr string) bool { return tcpReachable(addr) }

// tcpReachable 探测本机/远端端口可连（只建连不读写）。
func tcpReachable(addr string) bool {
	conn, err := net.DialTimeout(`tcp`, addr, probeDialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// isLocalAddr 判断地址是否指向本机（决定能否由面板拉起 x11vnc）。
func isLocalAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	trimmed := strings.Trim(host, `[]`)
	switch strings.ToLower(trimmed) {
	case `127.0.0.1`, `localhost`, `::1`, `0.0.0.0`, `::`:
		return true
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
