// container_create_rootless.go rootless Podman 创建容器预检。
//
// 面板以 root 运行时可以直接连普通用户的 rootless socket，但容器最终由该
// 用户的 Podman 进程创建，仍受用户命名空间与权限限制。这里不做硬阻断（部分
// 主机已放开 unprivileged port / 目录 ACL），只把会在引擎侧失败或降级的点
// 提前写进任务日志，避免用户只看到一条晦涩的 Podman 错误。
package container

import (
	"fmt"
	"strconv"
	"strings"
)

// rootlessCreateWarnings 返回目标引擎为普通用户 rootless Podman 时的预检提示。
func rootlessCreateWarnings(target EngineTarget, in *ContainerCreateInput) []string {
	if strings.Compare(target.Kind, `podman`) != 0 || strings.Compare(target.Owner, ``) == 0 || strings.Compare(target.Owner, `root`) == 0 {
		return nil
	}
	out := make([]string, 0, 4)
	for _, port := range in.Ports {
		host := strings.TrimSpace(port.HostPort)
		if strings.Compare(host, ``) == 0 {
			continue
		}
		n, err := strconv.Atoi(host)
		if err == nil && n > 0 && n < 1024 {
			out = append(out, fmt.Sprintf(
				`宿主端口 %d 属于特权端口，rootless Podman 默认不能绑定；请改用 1024 以上端口，或由管理员调整 net.ipv4.ip_unprivileged_port_start`,
				n))
			break
		}
	}
	if in.Privileged {
		out = append(out, `已勾选特权模式：rootless Podman 受用户命名空间限制，未必能获得全部宿主能力`)
	}
	binds := 0
	for _, mount := range in.Mounts {
		if strings.HasPrefix(strings.TrimSpace(mount.HostPath), `/`) {
			binds++
		}
	}
	if binds > 0 {
		out = append(out, `存在宿主机目录挂载：目标用户必须对这些路径有读/写权限，root 可读不代表 rootless Podman 可读`)
	}
	if in.MemoryMB > 0 || in.NanoCPUs > 0 {
		out = append(out, `已设置 CPU/内存限制：rootless 环境依赖 cgroup 委派，未委派时限制可能不生效或创建失败`)
	}
	return out
}
