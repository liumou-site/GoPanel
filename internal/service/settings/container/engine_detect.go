// engine_detect.go 本机容器引擎探测。
//
// 只做 socket / 端点存在性检查（stat 级开销），不发网络请求；
// 连通性与版本由容器服务的 Probe 负责。用于设置页引擎列表展示
// 与「多引擎并存必须显式选择」的判定。
package container

import (
	"net/url"
	"os"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// engineCatalog 已知引擎的默认端点与展示名（顺序即展示顺序）。
var engineCatalog = []settingsdata.EngineCandidate{
	{Kind: settingsdata.KindDocker, Label: `Docker`, Endpoint: settingsdata.DefaultDockerEndpoint},
	{Kind: settingsdata.KindKiri, Label: `Kiri`, Endpoint: settingsdata.DefaultKiriEndpoint},
	{Kind: settingsdata.KindPodman, Label: `Podman`, Endpoint: settingsdata.DefaultPodmanEndpoint},
}

// endpointExistsFn 端点存在性检查（单测可替换以模拟不同引擎组合）。
var endpointExistsFn = endpointExists

// DetectEngines 返回全部已知引擎候选及存在性（设置页引擎列表用）。
func DetectEngines() []settingsdata.EngineCandidate {
	out := make([]settingsdata.EngineCandidate, 0, len(engineCatalog))
	for _, c := range engineCatalog {
		c.Exists = endpointExistsFn(c.Endpoint)
		out = append(out, c)
	}
	return out
}

// AvailableEngines 返回本机实际可用的引擎候选：已知默认 socket 中存在的，
// 加上配置端点（自定义 socket 路径 / tcp）按存在性判定后补入，按端点去重。
func AvailableEngines(configured string) []settingsdata.EngineCandidate {
	out := make([]settingsdata.EngineCandidate, 0, len(engineCatalog)+1)
	seen := make(map[string]bool, len(engineCatalog)+1)
	for _, c := range engineCatalog {
		if !endpointExistsFn(c.Endpoint) {
			continue
		}
		c.Exists = true
		seen[c.Endpoint] = true
		out = append(out, c)
	}
	clean := strings.TrimSpace(configured)
	if clean != `` && !seen[clean] && endpointExistsFn(clean) {
		kind := DetectRuntimeKind(clean)
		out = append(out, settingsdata.EngineCandidate{
			Kind: kind, Label: KindLabel(kind), Endpoint: clean, Exists: true,
		})
	}
	return out
}

// RequiresEngineChoice 判定是否必须由用户显式选择默认引擎：
// 未显式选择（无 DOCKER_HOST、无 KV 保存记录）且本机检测到 ≥2 个引擎时为 true。
func RequiresEngineChoice() bool {
	if strings.TrimSpace(os.Getenv(`DOCKER_HOST`)) != `` {
		return false
	}
	cfg := RuntimeGet()
	if cfg.UserSelected {
		return false
	}
	return len(AvailableEngines(cfg.Endpoint)) >= 2
}

// endpointExists 判断端点是否实际存在：unix socket 查文件；
// tcp 等远程端点无法离线判定，视为存在（连通性交给 Probe）。
func endpointExists(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	if parsed.Scheme != `unix` {
		return true
	}
	_, err = os.Stat(parsed.Path)
	return err == nil
}

// SetEndpointExistsForTest 仅供单测替换端点存在性检查（返回还原函数）。
func SetEndpointExistsForTest(fn func(string) bool) func() {
	old := endpointExistsFn
	endpointExistsFn = fn
	return func() { endpointExistsFn = old }
}

// KindLabel 引擎类型的展示名（Docker / Kiri / Podman）。
func KindLabel(kind string) string {
	switch kind {
	case settingsdata.KindKiri:
		return `Kiri`
	case settingsdata.KindPodman:
		return `Podman`
	default:
		return `Docker`
	}
}
