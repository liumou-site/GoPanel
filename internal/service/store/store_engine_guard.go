// store_engine_guard.go 商店 Docker 应用与容器引擎的兼容性门禁 / 命令路由。
//
// Docker Compose 应用只能装到 Docker Engine API 兼容的引擎：Docker、Kiri、
// Podman、nerdctl 适配桥。LXC 是系统容器，没有 compose / 镜像 / 网络等价
// 语义，安装计划与实际执行都必须在服务端拒绝，不能只靠前端隐藏。
package service

import (
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// storeDockerEngineKinds 可以运行 Docker Compose 应用的引擎类型。
var storeDockerEngineKinds = map[string]bool{
	settingsdata.KindDocker:  true,
	settingsdata.KindKiri:    true,
	settingsdata.KindPodman:  true,
	settingsdata.KindNerdctl: true,
}

// checkStoreDockerEngine 校验当前引擎是否可运行 Docker 应用。
func checkStoreDockerEngine() error {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil {
		return fmt.Errorf(`无法确定当前容器引擎，请先在「容器管理 → 引擎」选择引擎: %w`, err)
	}
	if !storeDockerEngineKinds[kind] {
		return fmt.Errorf(`当前容器引擎为 %s，不支持 Docker Compose 应用；`+
			`请切换为 Docker / Kiri / Podman / nerdctl 后再安装`, kind)
	}
	return nil
}

// storeDockerArgs 给 docker CLI 参数补上当前引擎端点。
//
// 商店安装直接调用 `docker compose`，不经过容器管理服务；必须显式 `--host`
// 指向面板当前选中的引擎，否则会落到宿主默认 /var/run/docker.sock，导致
// “界面显示 Kiri，应用却装到 Docker”的分裂状态。
func storeDockerArgs(args ...string) []string {
	endpoint, _, err := containersvc.ResolveEndpoint()
	if err != nil || strings.Compare(endpoint, ``) == 0 {
		return args
	}
	return append([]string{`--host`, endpoint}, args...)
}
