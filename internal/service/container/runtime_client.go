// runtime_client.go 容器引擎客户端工厂与连通性探测。
//
// 所有面板侧 Docker Engine API 调用都从这里取客户端，避免各处散落
// WithHostFromEnv 而在切换到 Kiri 时漏改。端点优先级：
//  1. DOCKER_HOST 环境变量（兼容既有部署）
//  2. 系统设置中的 KV 值（面板切换入口）
//  3. config.toml [container_engine] 默认值（启动时注入）
package container

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"

	"github.com/moby/moby/client"
)

// runtimeProbeTimeout 保存前 / 页面主动探测的超时；只探测一次，不在读路径使用。
const runtimeProbeTimeout = 6 * time.Second

// resolveCacheTTL 端点解析结果的短缓存。
//
// 每次创建引擎客户端都会走一遍 ResolveEndpoint（读设置 + 引擎存在性扫描 +
// 用户 socket 目录扫描）。底层各探测已有短缓存，但整条链路在每请求路径上
// 仍是纯重复计算；这里把最终结果缓存极短时间，引擎保存时由
// ResetEndpointResolutionCache 立即失效。以 DOCKER_HOST 当前值作为缓存键：
// 环境变量变化（含单测 t.Setenv 注入伪引擎）立即绕过缓存。
const resolveCacheTTL = 3 * time.Second

var (
	resolveMu       sync.Mutex
	resolveCachedAt time.Time
	resolveEnvKey   string
	resolveEndpoint string
	resolveKind     string
	resolveErr      error
)

// ResetEndpointResolutionCache 清空端点解析缓存（引擎保存 / 运行时设置变更后调用）。
func ResetEndpointResolutionCache() {
	resolveMu.Lock()
	resolveCachedAt = time.Time{}
	resolveMu.Unlock()
}

// resolveEndpointCached ResolveEndpoint 的短 TTL 包装（见 resolveCacheTTL）。
func resolveEndpointCached() (string, string, error) {
	env := os.Getenv(`DOCKER_HOST`)
	resolveMu.Lock()
	if strings.Compare(env, resolveEnvKey) == 0 && time.Since(resolveCachedAt) < resolveCacheTTL {
		defer resolveMu.Unlock()
		return resolveEndpoint, resolveKind, resolveErr
	}
	resolveMu.Unlock()

	endpoint, kind, err := ResolveEndpoint()
	resolveMu.Lock()
	resolveEnvKey, resolveCachedAt = env, time.Now()
	resolveEndpoint, resolveKind, resolveErr = endpoint, kind, err
	resolveMu.Unlock()
	return endpoint, kind, err
}

// ResolveEndpoint 解析当前生效的引擎地址与类型。
// 显式来源（DOCKER_HOST 环境变量 / 系统设置保存）直接采用；
// 未显式选择时：本机仅 1 个引擎自动采用，≥2 个引擎返回错误要求先选择
// （不静默默认 Docker），0 个回退默认值。
func ResolveEndpoint() (string, string, error) {
	if host := strings.TrimSpace(os.Getenv(`DOCKER_HOST`)); strings.Compare(host, ``) != 0 {
		clean, err := containersettings.ValidateRuntimeEndpoint(host)
		if err != nil {
			return ``, ``, err
		}
		return clean, containersettings.DetectRuntimeKind(clean), nil
	}
	cfg := containersettings.RuntimeGet()
	clean, err := containersettings.ValidateRuntimeEndpoint(cfg.Endpoint)
	if err != nil {
		return ``, ``, err
	}
	kind := strings.ToLower(strings.TrimSpace(cfg.Kind))
	if strings.Compare(kind, ``) == 0 {
		kind = containersettings.DetectRuntimeKind(clean)
	}
	if cfg.UserSelected {
		if issue := containersettings.RuntimeEndpointIssue(clean, kind); strings.Compare(issue, ``) != 0 {
			return ``, ``, fmt.Errorf(`默认容器引擎不可用：%s，请在「应用管理 → 容器管理 → 引擎」重新选择`, issue)
		}
		return clean, kind, nil
	}
	candidates := containersettings.AvailableEngines(clean)
	switch len(candidates) {
	case 0:
		return clean, kind, nil
	case 1:
		return candidates[0].Endpoint, candidates[0].Kind, nil
	default:
		names := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			names = append(names, candidate.Label)
		}
		return ``, ``, fmt.Errorf(`检测到多个容器引擎（%s），请先在「应用管理 → 容器管理 → 引擎」中选择默认引擎`,
			strings.Join(names, `、`))
	}
}

// NewRuntimeClient 按当前设置创建客户端，并返回实际使用的端点。
func NewRuntimeClient() (*client.Client, string, error) {
	endpoint, _, err := resolveEndpointCached()
	if err != nil {
		return nil, ``, err
	}
	cli, err := newClientAt(endpoint)
	if err != nil {
		return nil, endpoint, err
	}
	return cli, endpoint, nil
}

// NewClientAt 按指定容器引擎端点创建客户端。
// 供跨模块按容器归属路由操作（如站点配置在非默认引擎容器内执行命令）。
func NewClientAt(endpoint string) (*client.Client, error) {
	return newClientAt(endpoint)
}

// newClientAt 按给定端点构造 moby 客户端（API 版本协商已由客户端默认开启）。
// 已纳管的远程端点若配置了 TLS / mTLS，优先使用面板保存的证书；未配置时
// 保留 DOCKER_CERT_PATH 环境变量的兼容行为。
func newClientAt(endpoint string) (*client.Client, error) {
	if tlsConfig, ok := containersettings.RemoteEngineTLSFor(endpoint); ok {
		return newClientAtWithTLS(endpoint, tlsConfig)
	}
	return client.New(client.WithHost(endpoint), client.WithTLSClientConfigFromEnv())
}

// newClientAtWithTLS 使用显式 TLS / mTLS 配置构造客户端；nil 表示沿用环境变量。
func newClientAtWithTLS(endpoint string, tlsConfig *settingsdata.RemoteEngineTLS) (*client.Client, error) {
	if tlsConfig == nil || !tlsConfig.Enabled {
		return client.New(client.WithHost(endpoint), client.WithTLSClientConfigFromEnv())
	}
	config, err := buildRemoteTLSConfig(tlsConfig)
	if err != nil {
		return nil, err
	}
	return client.New(
		client.WithHost(endpoint),
		client.WithHTTPClient(&http.Client{
			Transport:     &http.Transport{TLSClientConfig: config},
			CheckRedirect: client.CheckRedirect,
		}),
	)
}

// buildRemoteTLSConfig 读取 CA / 客户端证书与私钥，构造 TLS 客户端配置。
func buildRemoteTLSConfig(input *settingsdata.RemoteEngineTLS) (*tls.Config, error) {
	config := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		ServerName:         strings.TrimSpace(input.ServerName),
		InsecureSkipVerify: input.InsecureSkipVerify, // #nosec G402 -- 管理员显式选择，校验器已在保存时要求确认
	}
	if strings.TrimSpace(input.CAFile) != `` {
		pem, err := os.ReadFile(input.CAFile)
		if err != nil {
			return nil, fmt.Errorf(`读取 TLS CA 证书失败: %w`, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf(`TLS CA 证书不含有效 PEM 证书: %s`, input.CAFile)
		}
		config.RootCAs = pool
	}
	if strings.TrimSpace(input.CertFile) != `` && strings.TrimSpace(input.KeyFile) != `` {
		cert, err := tls.LoadX509KeyPair(input.CertFile, input.KeyFile)
		if err != nil {
			return nil, fmt.Errorf(`加载 mTLS 客户端证书失败: %w`, err)
		}
		config.Certificates = []tls.Certificate{cert}
	}
	return config, nil
}

// Probe 返回一次引擎探测的结果；endpoint 为空表示探测当前生效端点。
// 网络 / 权限失败不返回 error，而是以 Reachable=false + Message 表达，
// 方便设置页「测试连接」直接展示原因。
func Probe(endpoint string) settingsdata.RuntimeProbe {
	return ProbeWithTLS(endpoint, nil)
}

// ProbeWithTLS 使用显式 TLS 配置探测远程端点；tlsConfig 为 nil 时沿用
// 已纳管端点的保存配置或环境变量。
func ProbeWithTLS(endpoint string, tlsConfig *settingsdata.RemoteEngineTLS) settingsdata.RuntimeProbe {
	resolved := endpoint
	var kind string
	if strings.Compare(strings.TrimSpace(resolved), ``) == 0 {
		cur, k, err := ResolveEndpoint()
		if err != nil {
			return settingsdata.RuntimeProbe{Reachable: false, Message: err.Error()}
		}
		resolved, kind = cur, k
	} else {
		clean, err := containersettings.ValidateRuntimeEndpoint(resolved)
		if err != nil {
			return settingsdata.RuntimeProbe{Endpoint: resolved, Reachable: false, Message: err.Error()}
		}
		resolved, kind = clean, containersettings.DetectRuntimeKind(clean)
	}
	out := settingsdata.RuntimeProbe{Endpoint: resolved, Kind: kind, Owner: containersettings.OwnerOfEndpoint(resolved)}
	// 探测走真实解析（不经短缓存）：设置页「测试连接」要反映此刻的端点状态。

	var cli *client.Client
	var err error
	if tlsConfig != nil && tlsConfig.Enabled {
		cli, err = newClientAtWithTLS(resolved, tlsConfig)
	} else {
		cli, err = newClientAt(resolved)
	}
	if err != nil {
		out.Message = err.Error()
		return out
	}
	defer func() { _ = cli.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), runtimeProbeTimeout)
	defer cancel()
	if _, err = cli.Ping(ctx, client.PingOptions{}); err != nil {
		out.Message = probeConnectMessage(err)
		return out
	}
	if ver, verr := cli.ServerVersion(ctx, client.ServerVersionOptions{}); verr == nil {
		out.Version, out.APIVersion = ver.Version, ver.APIVersion
		for _, comp := range ver.Components {
			if strings.Contains(strings.ToLower(comp.Name), `podman`) {
				out.Kind = settingsdata.KindPodman
			}
		}
	}
	if info, ierr := cli.Info(ctx, client.InfoOptions{}); ierr == nil {
		name := strings.ToLower(info.Info.Name)
		osName := strings.ToLower(info.Info.OperatingSystem)
		if strings.Compare(name, `lxc`) == 0 || strings.Compare(osName, `lxc`) == 0 {
			out.Kind = settingsdata.KindLXC
		} else if strings.Compare(name, `nerdctl`) == 0 || strings.Compare(osName, `containerd`) == 0 {
			out.Kind = settingsdata.KindNerdctl
		} else if strings.Compare(name, `kiri`) == 0 || strings.Compare(osName, `kiri`) == 0 || strings.Compare(info.Info.DefaultRuntime, `kiri`) == 0 {
			out.Kind = settingsdata.KindKiri
		} else if strings.Compare(out.Kind, settingsdata.KindKiri) != 0 &&
			(strings.Contains(name, `podman`) || strings.Contains(osName, `podman`)) {
			out.Kind = settingsdata.KindPodman
		}
	}
	out.Reachable = true
	return out
}

// probeConnectMessage 把连接失败翻译成可执行的处置建议。
// unix socket 的 EACCES 多数是「面板运行用户不在引擎组 / 不在该用户会话」，
// 原文照抛会让排障停在 permission denied 上；这里给出 Kiri / Podman 的具体解法。
func probeConnectMessage(err error) string {
	text := strings.ToLower(err.Error())
	if strings.Contains(text, `permission denied`) || strings.Contains(text, `operation not permitted`) {
		return `无法连接引擎：当前面板用户没有该 socket 的访问权限。` +
			`Kiri 可执行 sudo kiri host-access <面板运行用户> 将其加入 kiri 组；` +
			`Podman 请改用对应用户的 rootless socket（/run/user/<uid>/podman/podman.sock）`
	}
	return fmt.Sprintf(`无法连接引擎：%v`, err)
}
