// user_engine_init.go 用户级引擎的自动初始化（添加时按目标用户拉起服务）。
//
// 痛点：用户级 Kiri / Podman 的 socket 只有「该用户自己启动过服务」才存在，
// 之前添加流程只能拒绝并让管理员手工登录该用户执行 `kiri daemon` /
// `podman system service`。本文件把这一步交给面板：以目标用户落地用户级
// systemd 服务并启动，随后由调用方重新探测端点。
//
//   - Podman：开启 linger（让 user manager 常驻、生成 /run/user/<uid>），
//     再 enable --now podman.socket；
//   - Kiri：写入 ~/.config/systemd/user/kiri.service 并 enable --now。
//
// 只使用固定命令与参数（不经过 shell），用户名来自 /etc/passwd 校验，
// 面板必须以 root 运行（runuser / loginctl 需要特权）。
package container

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

const (
	// userInitCommandTimeout 单条初始化命令超时（systemctl enable 通常秒级）。
	userInitCommandTimeout = 30 * time.Second
	// userInitRuntimeTimeout 等待 linger 触发 /run/user/<uid> 的上限。
	userInitRuntimeTimeout = 10 * time.Second
	// userInitSocketTimeout 等待引擎 socket 就绪的上限。
	userInitSocketTimeout = 15 * time.Second
	// userInitPollInterval 轮询间隔。
	userInitPollInterval = 200 * time.Millisecond
)

// kiriUserUnitTemplate 用户级 Kiri 服务单元：跟随用户 manager 常驻，
// 退出自动重启；ExecStart 用绝对路径避免 PATH 差异。
const kiriUserUnitTemplate = `[Unit]
Description=Kiri user daemon (GoPanel managed)

[Service]
Type=simple
ExecStart=%s daemon
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`

// 测试可替换的依赖：命令执行、目录/socket 等待。
var (
	userInitRunCommand   = runUserInitCommand
	userInitRunAsTarget  = runUserInitCommandAsUser
	userInitWaitForDir   = waitForDirPath
	userInitWaitForSock  = waitForUnixSocketPath
	userInitLookPath     = exec.LookPath
	userInitGeteuid      = os.Geteuid
	userInitKiriUnitPath = kiriUserUnitPath
)

// InitializeUserEngine 以目标用户初始化用户级引擎（幂等）。
//
// 调用方应先用 Probe 判断端点是否已可连，仅在未初始化时调用本函数。
func InitializeUserEngine(kind, username string) error {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		return fmt.Errorf(`仅 Linux 支持自动初始化用户级引擎`)
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	username = strings.TrimSpace(username)
	if strings.Compare(kind, settingsdata.KindKiri) != 0 && strings.Compare(kind, settingsdata.KindPodman) != 0 {
		return fmt.Errorf(`用户级引擎仅支持 kiri / podman，当前 %q`, kind)
	}
	if strings.Compare(username, ``) == 0 {
		return fmt.Errorf(`请选择系统用户`)
	}
	u, err := user.Lookup(username)
	if err != nil {
		return fmt.Errorf(`系统用户 %s 不存在（面板不负责创建用户）`, username)
	}
	if userInitGeteuid() != 0 {
		return fmt.Errorf(`面板需以 root 运行才能自动初始化用户级引擎`)
	}
	runtimeDir := userRuntimeDir(u.Uid)
	if _, err := userInitRunCommand(`loginctl`, `enable-linger`, u.Username); err != nil {
		return fmt.Errorf(`开启用户 linger 失败：%v`, err)
	}
	if err := userInitWaitForDir(runtimeDir, userInitRuntimeTimeout); err != nil {
		return fmt.Errorf(`用户 %s 的运行时目录 %s 未就绪：%v`, u.Username, runtimeDir, err)
	}
	if strings.Compare(kind, settingsdata.KindPodman) == 0 {
		return initUserPodman(u, runtimeDir)
	}
	return initUserKiri(u, runtimeDir)
}

// UserEngineUnitName 用户级引擎对应的 systemd 用户单元名（供错误提示定位服务）。
func UserEngineUnitName(kind string) string {
	if strings.EqualFold(strings.TrimSpace(kind), settingsdata.KindPodman) {
		return `podman.socket`
	}
	return `kiri.service`
}

// userRuntimeDir /run/user/<uid> 的固定位置。
func userRuntimeDir(uid string) string {
	return filepath.Join(`/run/user`, uid)
}

// initUserPodman 启动 rootless Podman 的 systemd socket。
func initUserPodman(u *user.User, runtimeDir string) error {
	out, err := userInitRunAsTarget(u, runtimeDir, `systemctl`, `--user`, `enable`, `--now`, `podman.socket`)
	if err != nil {
		return fmt.Errorf(`以用户 %s 启动 podman.socket 失败：%v%s`, u.Username, err, userInitOutputSuffix(out))
	}
	socket := filepath.Join(runtimeDir, `podman`, `podman.sock`)
	if err := userInitWaitForSock(socket, userInitSocketTimeout); err != nil {
		return fmt.Errorf(`podman.socket 已启动但端点 %s 未就绪：%v`, socket, err)
	}
	return nil
}

// initUserKiri 写入用户级 kiri.service 并启动。
func initUserKiri(u *user.User, runtimeDir string) error {
	binary, err := userInitLookPath(`kiri`)
	if err != nil {
		return fmt.Errorf(`宿主机未安装 kiri（PATH 中找不到可执行文件）`)
	}
	unitPath := userInitKiriUnitPath(u)
	created, err := ensureKiriUserUnit(u, unitPath, binary)
	if err != nil {
		return err
	}
	if created {
		out, err := userInitRunAsTarget(u, runtimeDir, `systemctl`, `--user`, `daemon-reload`)
		if err != nil {
			return fmt.Errorf(`重新加载用户级 systemd 失败：%v%s`, err, userInitOutputSuffix(out))
		}
	}
	out, err := userInitRunAsTarget(u, runtimeDir, `systemctl`, `--user`, `enable`, `--now`, `kiri.service`)
	if err != nil {
		return fmt.Errorf(`以用户 %s 启动 kiri.service 失败：%v%s`, u.Username, err, userInitOutputSuffix(out))
	}
	socket := filepath.Join(u.HomeDir, `.kiri`, `run`, `docker.sock`)
	if err := userInitWaitForSock(socket, userInitSocketTimeout); err != nil {
		return fmt.Errorf(`kiri.service 已启动但端点 %s 未就绪：%v`, socket, err)
	}
	return nil
}

// kiriUserUnitPath 用户级 Kiri 单元路径（~/.config/systemd/user/kiri.service）。
func kiriUserUnitPath(u *user.User) string {
	return filepath.Join(u.HomeDir, `.config`, `systemd`, `user`, `kiri.service`)
}

// ensureKiriUserUnit 单元不存在时写入（不覆盖既有文件，尊重用户自定义）。
func ensureKiriUserUnit(u *user.User, path, binary string) (bool, error) {
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return false, nil
	}
	if err := ensureDirOwnedBy(u, filepath.Dir(path)); err != nil {
		return false, fmt.Errorf(`创建用户级 systemd 目录失败：%v`, err)
	}
	content := fmt.Sprintf(kiriUserUnitTemplate, binary)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil { // #nosec G306 -- 用户级 unit 规范 0644
		return false, fmt.Errorf(`写入 %s 失败：%v`, path, err)
	}
	if err := chownToUser(path, u); err != nil {
		return false, fmt.Errorf(`设置 %s 属主失败：%v`, path, err)
	}
	return true, nil
}

// ensureDirOwnedBy 创建目录并把本次新建的各级目录改成目标用户属主，
// 避免 root 建的 ~/.config 让该用户后续无法维护自己的 unit。
func ensureDirOwnedBy(u *user.User, dir string) error {
	created := make([]string, 0, 3)
	for current := dir; strings.HasPrefix(current, u.HomeDir) && strings.Compare(current, u.HomeDir) != 0; current = filepath.Dir(current) {
		if _, err := os.Stat(current); err == nil {
			break
		}
		created = append(created, current)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil { // #nosec G301 -- ~/.config 家目录内部
		return err
	}
	for _, item := range created {
		if err := chownToUser(item, u); err != nil {
			return err
		}
	}
	return nil
}

// chownToUser 仅 root 下改属主；非 root（单测）按成功处理。
func chownToUser(path string, u *user.User) error {
	if os.Geteuid() != 0 {
		return nil
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return fmt.Errorf(`用户 %s 的 uid 非法: %w`, u.Username, err)
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return fmt.Errorf(`用户 %s 的 gid 非法: %w`, u.Username, err)
	}
	return os.Chown(path, uid, gid)
}

// runUserInitCommand 以 root 执行固定命令并合并输出。
func runUserInitCommand(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), userInitCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- 固定命令名与常量参数
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return out.String(), fmt.Errorf(`命令 %s 超时（%s）`, name, userInitCommandTimeout)
	}
	return out.String(), err
}

// runUserInitCommandAsUser 以目标用户执行命令（runuser 切换 uid，不经 shell）。
func runUserInitCommandAsUser(u *user.User, runtimeDir, name string, args ...string) (string, error) {
	base := []string{`-u`, u.Username, `--`, `env`,
		`XDG_RUNTIME_DIR=` + runtimeDir,
		`DBUS_SESSION_BUS_ADDRESS=unix:path=` + filepath.Join(runtimeDir, `bus`),
		`SYSTEMD_COLORS=0`,
		`NO_COLOR=1`,
		`LANG=C.UTF-8`,
		name,
	}
	return userInitRunCommand(`runuser`, append(base, args...)...)
}

// userInitOutputSuffix 把命令输出截断为错误后缀，避免超长错误消息。
func userInitOutputSuffix(out string) string {
	trimmed := strings.TrimSpace(out)
	if strings.Compare(trimmed, ``) == 0 {
		return ``
	}
	if len(trimmed) > 300 {
		trimmed = trimmed[:300] + `…`
	}
	return `（输出：` + trimmed + `）`
}

// waitForDirPath 轮询等待目录出现。
func waitForDirPath(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(`等待目录 %s 超时（%s）`, path, timeout)
		}
		time.Sleep(userInitPollInterval)
	}
}

// waitForUnixSocketPath 轮询等待 unix socket 就绪。
func waitForUnixSocketPath(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if info, err := os.Stat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(`等待 socket %s 超时（%s）`, path, timeout)
		}
		time.Sleep(userInitPollInterval)
	}
}
