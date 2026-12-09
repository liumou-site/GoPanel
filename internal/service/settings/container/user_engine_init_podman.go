// user_engine_init_podman.go rootless Podman 用户级 socket 的兜底初始化。
//
// 部分发行版安装了 podman 却没有随包提供 podman.socket 用户单元，直接
// enable 会报「Unit podman.socket does not exist」。此时按 upstream 标准内容
// 在目标用户的 ~/.config/systemd/user 下生成 socket + service 单元，
// daemon-reload 后重试；既有单元一律不覆盖。
package container

import (
	"fmt"
	"os/user"
	"path/filepath"
	"strings"
)

// podmanUserSocketUnitTemplate 用户级 Podman socket：显式指向约定端点，
// 避免不同发行版 %t 展开差异；由 podman.service 接手 socket 激活。
const podmanUserSocketUnitTemplate = `[Unit]
Description=Podman API Socket (GoPanel managed)
Documentation=man:podman-system-service(1)

[Socket]
ListenSocket=%s
Service=podman.service

[Install]
WantedBy=sockets.target
`

// podmanUserServiceUnitTemplate 用户级 Podman API 服务；ExecStart 用绝对路径。
const podmanUserServiceUnitTemplate = `[Unit]
Description=Podman API Service (GoPanel managed)
Requires=podman.socket
After=podman.socket

[Service]
Type=simple
ExecStart=%s system service --time=0
KillMode=process
`

var userInitPodmanUnitPaths = podmanUserUnitPaths

// initUserPodman 启动 rootless Podman 的 systemd socket；单元缺失时自动生成。
func initUserPodman(u *user.User, runtimeDir string) error {
	const unit = `podman.socket`
	out, err := userInitRunAsTarget(u, runtimeDir, `systemctl`, `--user`, `enable`, `--now`, unit)
	if err != nil {
		if !userInitUnitMissing(out) {
			return fmt.Errorf(`以用户 %s 启动 podman.socket 失败：%v%s`, u.Username, err, userInitOutputSuffix(out))
		}
		// 单元不存在：确认宿主机确实有 podman，再生成面板托管的用户级单元。
		binary, lookErr := userInitLookPath(`podman`)
		if lookErr != nil {
			return fmt.Errorf(`宿主机未安装 podman（PATH 中找不到可执行文件），请先安装 podman 后重试：%v`, lookErr)
		}
		socketUnit, serviceUnit := userInitPodmanUnitPaths(u)
		created, unitErr := ensurePodmanUserUnits(u, socketUnit, serviceUnit, runtimeDir, binary)
		if unitErr != nil {
			return fmt.Errorf(`生成 podman 用户级 systemd 单元失败：%v`, unitErr)
		}
		if created {
			reloadOut, reloadErr := userInitRunAsTarget(u, runtimeDir, `systemctl`, `--user`, `daemon-reload`)
			if reloadErr != nil {
				return fmt.Errorf(`重新加载用户级 systemd 失败：%v%s`, reloadErr, userInitOutputSuffix(reloadOut))
			}
		}
		out, err = userInitRunAsTarget(u, runtimeDir, `systemctl`, `--user`, `enable`, `--now`, unit)
		if err != nil {
			return fmt.Errorf(`以用户 %s 启动 podman.socket 失败（已生成用户级单元）：%v%s`, u.Username, err, userInitOutputSuffix(out))
		}
	}
	socket := filepath.Join(runtimeDir, `podman`, `podman.sock`)
	if err := userInitWaitForSock(socket, userInitSocketTimeout); err != nil {
		return fmt.Errorf(`podman.socket 已启动但端点 %s 未就绪：%v`, socket, err)
	}
	return nil
}

// podmanUserUnitPaths 用户级 Podman 单元路径（~/.config/systemd/user）。
func podmanUserUnitPaths(u *user.User) (string, string) {
	dir := filepath.Join(u.HomeDir, `.config`, `systemd`, `user`)
	return filepath.Join(dir, `podman.socket`), filepath.Join(dir, `podman.service`)
}

// ensurePodmanUserUnits 仅在单元缺失时落盘，返回本次是否新建了文件。
func ensurePodmanUserUnits(u *user.User, socketPath, servicePath, runtimeDir, binary string) (bool, error) {
	socketContent := fmt.Sprintf(podmanUserSocketUnitTemplate, filepath.Join(runtimeDir, `podman`, `podman.sock`))
	serviceContent := fmt.Sprintf(podmanUserServiceUnitTemplate, binary)
	createdSocket, err := ensureUserUnit(u, socketPath, socketContent)
	if err != nil {
		return false, err
	}
	createdService, err := ensureUserUnit(u, servicePath, serviceContent)
	if err != nil {
		return false, err
	}
	return createdSocket || createdService, nil
}

// userInitUnitMissing 识别 systemd enable 的「单元不存在」输出（LANG=C.UTF-8）。
func userInitUnitMissing(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, `does not exist`) ||
		strings.Contains(lower, `not found`) ||
		strings.Contains(lower, `no such file`)
}
