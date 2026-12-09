// export_network.go 网络的 compose 转换。
package container

import (
	"fmt"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// composeDefaultNetwork 默认 bridge 网络名：compose 中不显式声明，交由默认网络表达。
const composeDefaultNetwork = network.NetworkBridge

// buildNetworks 转换网络配置：返回 networks 列表 / network_mode / 网络别名。
func buildNetworks(c *container.InspectResponse, warnings *[]string) (list []string, mode string, aliases map[string][]string) {
	hc := c.HostConfig
	ns := c.NetworkSettings
	// 注意：moby 的 NetworkMode.IsHost 在 Windows 构建下恒为 false（桩实现），
	// 这里用字符串比较兜底，保证跨平台一致。
	if strings.EqualFold(string(hc.NetworkMode), network.NetworkHost) || hc.NetworkMode.IsNone() || hc.NetworkMode.IsContainer() {
		if hc.NetworkMode.IsContainer() {
			*warnings = append(*warnings, fmt.Sprintf(
				`容器网络为 container:%s 模式，compose 需目标容器同时存在`, hc.NetworkMode.ConnectedContainer()))
		}
		return nil, hc.NetworkMode.NetworkName(), nil
	}
	if ns == nil || len(ns.Networks) == 0 {
		return nil, ``, nil
	}
	names := make([]string, 0, len(ns.Networks))
	aliases = map[string][]string{}
	for name, ep := range ns.Networks {
		if strings.Compare(name, composeDefaultNetwork) == 0 {
			continue
		}
		names = append(names, name)
		if ep != nil && len(ep.Aliases) > 0 {
			aliases[name] = ep.Aliases
		}
	}
	sort.Strings(names)
	return names, ``, aliases
}

// applyNetworkDecls 为自定义网络补充顶层 networks 声明（external，避免重建时改建网络）。
func applyNetworkDecls(file *ComposeFile, svc *ComposeSvc) {
	if len(svc.Networks) == 0 {
		return
	}
	file.Networks = map[string]*ComposeNet{}
	for _, name := range svc.Networks {
		file.Networks[name] = &ComposeNet{External: true, Name: name}
	}
}
