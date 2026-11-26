// runtime_client.go 容器引擎客户端工厂与连通性探测。
//
// 所有面板侧 Docker Engine API 调用都从这里取客户端，避免各处散落
// WithHostFromEnv 而在切换到 Kiri 时漏改。端点优先级：
//  1. DOCKER_HOST 环境变量（兼容既有部署）
//  2. 系统设置中的 KV 值（面板切换入口）
//  3. config.toml [container_engine] 默认值（启动时注入）
package docker

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/docker"
	dockersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/docker"

	"github.com/moby/moby/client"
)

// runtimeProbeTimeout 保存前 / 页面主动探测的超时；只探测一次，不在读路径使用。
const runtimeProbeTimeout = 6 * time.Second

// ResolveEndpoint 解析当前生效的引擎地址与类型。
func ResolveEndpoint() (string, string, error) {
	if host := strings.TrimSpace(os.Getenv(`DOCKER_HOST`)); host != `` {
		clean, err := dockersettings.ValidateRuntimeEndpoint(host)
		if err != nil {
			return ``, ``, err
		}
		return clean, dockersettings.DetectRuntimeKind(clean), nil
	}
	cfg := dockersettings.RuntimeGet()
	clean, err := dockersettings.ValidateRuntimeEndpoint(cfg.Endpoint)
	if err != nil {
		return ``, ``, err
	}
	kind := strings.ToLower(strings.TrimSpace(cfg.Kind))
	if kind == `` {
		kind = dockersettings.DetectRuntimeKind(clean)
	}
	return clean, kind, nil
}

// NewRuntimeClient 按当前设置创建客户端，并返回实际使用的端点。
func NewRuntimeClient() (*client.Client, string, error) {
	endpoint, _, err := ResolveEndpoint()
	if err != nil {
		return nil, ``, err
	}
	cli, err := newClientAt(endpoint)
	if err != nil {
		return nil, endpoint, err
	}
	return cli, endpoint, nil
}

// newClientAt 按给定端点构造 moby 客户端（保留 API 版本协商以兼容老引擎）。
func newClientAt(endpoint string) (*client.Client, error) {
	return client.New(client.WithHost(endpoint), client.WithTLSClientConfigFromEnv(),
		client.WithAPIVersionNegotiation())
}

// Probe 返回一次引擎探测的结果；endpoint 为空表示探测当前生效端点。
// 网络 / 权限失败不返回 error，而是以 Reachable=false + Message 表达，
// 方便设置页「测试连接」直接展示原因。
func Probe(endpoint string) settingsdata.RuntimeProbe {
	resolved := endpoint
	var kind string
	if strings.TrimSpace(resolved) == `` {
		cur, k, err := ResolveEndpoint()
		if err != nil {
			return settingsdata.RuntimeProbe{Reachable: false, Message: err.Error()}
		}
		resolved, kind = cur, k
	} else {
		clean, err := dockersettings.ValidateRuntimeEndpoint(resolved)
		if err != nil {
			return settingsdata.RuntimeProbe{Endpoint: resolved, Reachable: false, Message: err.Error()}
		}
		resolved, kind = clean, dockersettings.DetectRuntimeKind(clean)
	}
	out := settingsdata.RuntimeProbe{Endpoint: resolved, Kind: kind}
	cli, err := newClientAt(resolved)
	if err != nil {
		out.Message = err.Error()
		return out
	}
	defer func() { _ = cli.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), runtimeProbeTimeout)
	defer cancel()
	if _, err = cli.Ping(ctx, client.PingOptions{}); err != nil {
		out.Message = fmt.Sprintf(`无法连接引擎：%v`, err)
		return out
	}
	if ver, verr := cli.ServerVersion(ctx, client.ServerVersionOptions{}); verr == nil {
		out.Version, out.APIVersion = ver.Version, ver.APIVersion
	}
	if info, ierr := cli.Info(ctx, client.InfoOptions{}); ierr == nil {
		name := strings.ToLower(info.Info.Name)
		osName := strings.ToLower(info.Info.OperatingSystem)
		if name == `kiri` || osName == `kiri` || info.Info.DefaultRuntime == `kiri` {
			out.Kind = settingsdata.KindKiri
		}
	}
	out.Reachable = true
	return out
}
