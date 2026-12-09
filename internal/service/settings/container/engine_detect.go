// engine_detect.go 本机容器引擎探测。
//
// 只做 socket / 端点存在性与可连性检查（stat 级开销），不发网络请求；
// 连通性与版本由容器服务的 Probe 负责。用于设置页引擎列表展示
// 与「多引擎并存必须显式选择」的判定。
//
// 除系统级默认端点外，还会扫描普通用户自己的 rootless Podman / 用户态 Kiri
// socket（见 engine_user_sockets.go），使面板能以 root 身份纳管其他用户的容器。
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
	{Kind: settingsdata.KindNerdctl, Label: `nerdctl`, Endpoint: settingsdata.DefaultNerdctlEndpoint},
	{Kind: settingsdata.KindLXC, Label: `LXC`, Endpoint: settingsdata.DefaultLXCEndpoint},
}

// endpointExistsFn 端点存在性检查（单测可替换以模拟不同引擎组合）。
var endpointExistsFn = endpointExists

// DetectEngines 返回全部已知引擎候选及存在性 / 可连性（设置页引擎列表用）。
func DetectEngines() []settingsdata.EngineCandidate {
	out := make([]settingsdata.EngineCandidate, 0, len(engineCatalog)+8)
	seen := make(map[string]bool, len(engineCatalog)+8)
	appendCandidate := func(candidate settingsdata.EngineCandidate) {
		if seen[candidate.Endpoint] {
			return
		}
		seen[candidate.Endpoint] = true
		out = append(out, candidate)
	}
	for _, c := range engineCatalog {
		owner := OwnerOfEndpoint(c.Endpoint)
		c.Owner = owner
		c.Label = CandidateLabel(c.Kind, owner)
		c.Exists = endpointExistsFn(c.Endpoint)
		c.Accessible = c.Exists && endpointAccessible(c.Endpoint)
		appendCandidate(c)
	}
	// 普通用户自己的引擎端点：存在即列出，面板（root）通常可直接连接。
	for _, c := range UserEngineCandidates() {
		c.Accessible = endpointAccessible(c.Endpoint)
		appendCandidate(c)
	}
	// 显式纳管的用户级引擎：覆盖扫描出的同名端点（豁免用户态 Kiri 的受限
	// 标记），保证设置页、多引擎聚合与写操作路由三处口径一致。
	for _, managed := range UserEnginesGet().Engines {
		candidate := settingsdata.EngineCandidate{
			Kind:     managed.Kind,
			Label:    CandidateLabel(managed.Kind, managed.Owner),
			Endpoint: managed.Endpoint,
			Owner:    managed.Owner,
		}
		candidate.Exists = endpointExistsFn(managed.Endpoint)
		candidate.Accessible = candidate.Exists && endpointAccessible(managed.Endpoint)
		replaced := false
		for i := range out {
			if strings.Compare(out[i].Endpoint, managed.Endpoint) == 0 {
				out[i] = candidate
				replaced = true
				break
			}
		}
		if !replaced {
			appendCandidate(candidate)
		}
	}
	// 显式纳管的远程引擎：tcp 端点不做存在性检查，可达性由 Probe 按需探测。
	for _, remote := range RemoteEnginesGet().Engines {
		appendCandidate(settingsdata.EngineCandidate{
			Kind:       remote.Kind,
			Label:      remote.Label,
			Endpoint:   remote.Endpoint,
			Owner:      RemoteEngineHost(remote.Endpoint),
			Exists:     true,
			Accessible: true,
		})
	}
	return out
}

// AvailableEngines 返回本机实际可用的引擎候选：已知默认 socket 中存在的、
// 普通用户自己的引擎端点，加上配置端点（自定义 socket 路径 / tcp）按存在性
// 与可连性判定后补入，按端点去重。
// 「可连」很关键：面板以普通用户身份运行时，root 所有的 socket 虽然存在却
// 连不上，不能算可用，否则会误报「多引擎并存」并拒绝服务。
func AvailableEngines(configured string) []settingsdata.EngineCandidate {
	out := make([]settingsdata.EngineCandidate, 0, len(engineCatalog)+8)
	seen := make(map[string]bool, len(engineCatalog)+8)
	for _, c := range DetectEngines() {
		if !c.Exists || !c.Accessible || strings.Compare(c.RestrictedReason, ``) != 0 {
			continue
		}
		seen[c.Endpoint] = true
		out = append(out, c)
	}
	clean := strings.TrimSpace(configured)
	if strings.Compare(clean, ``) != 0 && !seen[clean] && endpointExistsFn(clean) && endpointAccessible(clean) {
		kind := DetectRuntimeKind(clean)
		// 自定义端点也必须应用引擎限制：config.toml 或历史保存可能指向
		// 普通用户的 Kiri socket，那里的容器创建会直接报 needs root。
		if strings.Compare(EndpointRestriction(kind, clean), ``) != 0 {
			return out
		}
		owner := OwnerOfEndpoint(clean)
		out = append(out, settingsdata.EngineCandidate{
			Kind: kind, Label: CandidateLabel(kind, owner), Endpoint: clean,
			Owner: owner, Exists: true, Accessible: true,
		})
	}
	return out
}

// RequiresEngineChoice 判定是否必须由用户显式选择默认引擎：
// 未显式选择（无 DOCKER_HOST、无 KV 保存记录）且本机检测到 ≥2 个引擎时为 true。
func RequiresEngineChoice() bool {
	if strings.Compare(strings.TrimSpace(os.Getenv(`DOCKER_HOST`)), ``) != 0 {
		return false
	}
	cfg := RuntimeGet()
	if cfg.UserSelected {
		// 历史保存的端点可能已失效（用户注销 / podman.socket 停止），此时
		// 不应继续把它当默认引擎；让列表降级聚合其他可用引擎。
		return strings.Compare(RuntimeEndpointIssue(cfg.Endpoint, cfg.Kind), ``) != 0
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
	if !strings.EqualFold(parsed.Scheme, `unix`) {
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

// KindLabel 引擎类型的展示名（Docker / Kiri / Podman / nerdctl / LXC）。
func KindLabel(kind string) string {
	switch kind {
	case settingsdata.KindKiri:
		return `Kiri`
	case settingsdata.KindPodman:
		return `Podman`
	case settingsdata.KindNerdctl:
		return `nerdctl`
	case settingsdata.KindLXC:
		return `LXC`
	default:
		return `Docker`
	}
}
