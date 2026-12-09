// engine_kind.go 引擎类型与 Docker Engine API 兼容性的统一判断。
package container

import (
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// IsDockerCompatibleKind 判断引擎类型是否提供 Docker Engine API 语义。
//
// LXC 是系统容器，镜像 / 网络 / 卷都没有 Docker 等价语义；其余四种
// （docker / kiri / podman / nerdctl 适配桥）都可以直接用 moby 客户端访问。
func IsDockerCompatibleKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case settingsdata.KindDocker, settingsdata.KindKiri,
		settingsdata.KindPodman, settingsdata.KindNerdctl:
		return true
	}
	return false
}
