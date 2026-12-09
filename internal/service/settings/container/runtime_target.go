// runtime_target.go 容器引擎「类型 + 端点」的归一化。
//
// 引擎类型和 socket 必须指向同一个引擎；否则面板会连 Docker socket 却把
// 容器归属标成 LXC。这里集中维护已知默认 socket 与类型的对应关系，并供
// 设置保存、历史配置加载和多引擎列表归属复用。
package container

import (
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// DefaultEndpointForKind 返回引擎类型的默认 socket；未知类型返回空串。
func DefaultEndpointForKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case settingsdata.KindKiri:
		return settingsdata.DefaultKiriEndpoint
	case settingsdata.KindPodman:
		return settingsdata.DefaultPodmanEndpoint
	case settingsdata.KindNerdctl:
		return settingsdata.DefaultNerdctlEndpoint
	case settingsdata.KindLXC:
		return settingsdata.DefaultLXCEndpoint
	case settingsdata.KindDocker:
		return settingsdata.DefaultDockerEndpoint
	default:
		return ``
	}
}

// CatalogKindOfEndpoint 返回已知引擎默认 socket 对应的类型（自定义端点返回 false）。
func CatalogKindOfEndpoint(endpoint string) (string, bool) {
	switch strings.TrimSpace(endpoint) {
	case settingsdata.DefaultDockerEndpoint:
		return settingsdata.KindDocker, true
	case settingsdata.DefaultKiriEndpoint:
		return settingsdata.KindKiri, true
	case settingsdata.DefaultPodmanEndpoint:
		return settingsdata.KindPodman, true
	case settingsdata.DefaultNerdctlEndpoint:
		return settingsdata.KindNerdctl, true
	case settingsdata.DefaultLXCEndpoint:
		return settingsdata.KindLXC, true
	default:
		return ``, false
	}
}

// NormalizeEndpointAndKind 把「引擎类型 + 端点」收敛成一致组合。
//
// 指定了引擎类型但端点仍是另一种引擎的默认 socket（例如从 Docker 切到
// LXC 时前端/历史请求只改了 kind）时，自动换成该类型的默认 socket；否则
// 后端会连 Docker socket 却把结果标成 LXC，容器归属全部串台。
// 自定义端点保留原地址，类型留空时按路径推断。
func NormalizeEndpointAndKind(rawEndpoint, rawKind string) (string, string, error) {
	endpoint, err := ValidateRuntimeEndpoint(rawEndpoint)
	if err != nil {
		return ``, ``, err
	}
	kind := strings.ToLower(strings.TrimSpace(rawKind))
	if strings.Compare(kind, ``) != 0 && !isSupportedKind(kind) {
		return ``, ``, fmt.Errorf(`不支持的容器引擎类型：%s`, rawKind)
	}
	if strings.Compare(endpoint, ``) == 0 {
		if strings.Compare(kind, ``) == 0 {
			return ``, ``, nil
		}
		return DefaultEndpointForKind(kind), kind, nil
	}
	if catalogKind, ok := CatalogKindOfEndpoint(endpoint); ok {
		if strings.Compare(kind, ``) == 0 || strings.EqualFold(kind, catalogKind) {
			return endpoint, catalogKind, nil
		}
		// 显式选择的类型优先：切到该类型的默认 socket，避免类型与端点错配。
		return DefaultEndpointForKind(kind), kind, nil
	}
	if strings.Compare(kind, ``) == 0 {
		kind = DetectRuntimeKind(endpoint)
	}
	return endpoint, kind, nil
}
