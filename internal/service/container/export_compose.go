// export_compose.go 把 docker inspect 结果转换为 compose 服务定义。
//
// 转换目标是「可用 docker compose up -d 重建」：镜像、命令、环境变量、端口、
// 挂载、网络、重启策略、资源限制等全部保留，运行时态（IP/创建时间/状态）丢弃。
package container

import (
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// buildCompose 由 inspect 结果生成单服务 compose 文件。
// serviceKey 为 services 下的键名（容器名去除非法字符后的安全标识）。
func buildCompose(c *container.InspectResponse, serviceKey string) (*ComposeFile, []string) {
	warnings := []string{}
	svc := &ComposeSvc{}
	cfg := c.Config
	hc := c.HostConfig
	if cfg == nil || hc == nil {
		return &ComposeFile{Services: map[string]*ComposeSvc{serviceKey: svc}},
			[]string{`容器配置缺失（Config/HostConfig 为空），仅导出容器名`}
	}
	svc.Image = cfg.Image
	svc.ContainerName = strings.TrimPrefix(c.Name, `/`)
	svc.Hostname = cfg.Hostname
	svc.Domainname = cfg.Domainname
	svc.User = cfg.User
	svc.WorkingDir = cfg.WorkingDir
	svc.Entrypoint = cfg.Entrypoint
	svc.Command = cfg.Cmd
	svc.Environment = cfg.Env
	svc.Tty = cfg.Tty
	svc.StdinOpen = cfg.OpenStdin
	svc.Labels = cfg.Labels
	svc.StopSignal = cfg.StopSignal
	if cfg.StopTimeout != nil {
		svc.StopGrace = durationSeconds(*cfg.StopTimeout)
	}
	svc.Healthcheck = buildHealthcheck(cfg.Healthcheck)
	svc.Restart = string(hc.RestartPolicy.Name)
	if hc.AutoRemove {
		warnings = append(warnings, `容器启用了 auto_remove，compose 无法完全等价（重建后不会自动删除）`)
	}
	svc.Privileged = hc.Privileged
	svc.ReadOnly = hc.ReadonlyRootfs
	svc.Init = hc.Init
	svc.CapAdd = hc.CapAdd
	svc.CapDrop = hc.CapDrop
	svc.SecurityOpt = hc.SecurityOpt
	svc.Sysctls = hc.Sysctls
	svc.ExtraHosts = hc.ExtraHosts
	svc.DNS = addrStrings(hc.DNS)
	svc.DNSSearch = hc.DNSSearch
	svc.Pid = nonDefaultContainerMode(string(hc.PidMode))
	svc.Ipc = nonDefaultContainerMode(string(hc.IpcMode))
	svc.CgroupParent = hc.CgroupParent
	if hc.ShmSize > 0 {
		svc.ShmSize = byteSize(hc.ShmSize)
	}
	svc.Logging = buildLogging(hc.LogConfig)
	svc.Ports = buildPorts(hc.PortBindings, cfg.ExposedPorts)
	svc.Expose = buildExpose(hc.PortBindings, cfg.ExposedPorts)
	svc.Volumes, svc.Tmpfs = buildVolumes(hc, &warnings)
	svc.Devices = buildDevices(hc.Devices)
	svc.Ulimits = buildUlimits(hc.Ulimits)
	svc.Deploy, svc.CPUShares, svc.CPUPeriod, svc.CPUQuota, svc.CPUSet,
		svc.MemLimit, svc.MemReserve, svc.MemSwapLimit = buildResources(hc)
	svc.Networks, svc.NetworkMode, svc.Aliases = buildNetworks(c, &warnings)
	file := &ComposeFile{Services: map[string]*ComposeSvc{serviceKey: svc}}
	applyNetworkDecls(file, svc)
	applyVolumeDecls(file, hc, &warnings)
	return file, warnings
}

// buildHealthcheck 转换健康检查（Docker 用纳秒整数，compose 用时长字符串）。
func buildHealthcheck(h *container.HealthConfig) *ComposeHealth {
	if h == nil || len(h.Test) == 0 {
		return nil
	}
	out := &ComposeHealth{Test: h.Test, Retries: h.Retries}
	if h.Interval > 0 {
		out.Interval = h.Interval.String()
	}
	if h.Timeout > 0 {
		out.Timeout = h.Timeout.String()
	}
	if h.StartPeriod > 0 {
		out.StartPeriod = h.StartPeriod.String()
	}
	return out
}

// buildLogging 转换日志驱动；空驱动表示沿用引擎默认，不输出。
func buildLogging(lc container.LogConfig) *ComposeLogging {
	if strings.Compare(strings.TrimSpace(lc.Type), ``) == 0 {
		return nil
	}
	return &ComposeLogging{Driver: lc.Type, Options: lc.Config}
}

// buildPorts 生成 ports 列表：「宿主IP:宿主端口:容器端口/协议」。
func buildPorts(bindings network.PortMap, exposed network.PortSet) []string {
	out := []string{}
	for _, port := range sortedPorts(bindings) {
		for _, b := range bindings[port] {
			// 宿主端口与 IP 均缺失时退化为「仅容器端口」（随机宿主机端口），
			// 其余情况统一带协议后缀，避免「80:80」与「80:80/udp」歧义。
			if strings.Compare(b.HostPort, ``) == 0 && !b.HostIP.IsValid() {
				out = append(out, port.Port())
				continue
			}
			out = append(out, portSpec(port, b))
		}
	}
	_ = exposed
	return out
}

// portSpec 生成单条端口映射串，仅 tcp 省略协议后缀（与 compose 官方文档一致）。
func portSpec(port network.Port, b network.PortBinding) string {
	proto := string(port.Proto())
	suffix := ``
	// 仅 tcp 可省略协议后缀；udp / sctp 必须显式声明
	if strings.Compare(proto, string(network.TCP)) != 0 {
		suffix = `/` + proto
	}
	switch {
	case strings.Compare(b.HostPort, ``) == 0 && !b.HostIP.IsValid():
		// 既无宿主端口也无宿主 IP：仅暴露容器端口（由引擎随机分配宿主端口）
		return port.Port()
	case !b.HostIP.IsValid():
		return b.HostPort + `:` + port.Port() + suffix
	case strings.Compare(b.HostPort, ``) == 0:
		return b.HostIP.String() + `::` + port.Port() + suffix
	default:
		return b.HostIP.String() + `:` + b.HostPort + `:` + port.Port() + suffix
	}
}

// buildExpose 生成 expose 列表：仅被显式 EXPOSE 但未映射到宿主机的端口。
func buildExpose(bindings network.PortMap, exposed network.PortSet) []string {
	if len(exposed) == 0 {
		return nil
	}
	out := []string{}
	for _, port := range sortedPorts(exposed) {
		if _, mapped := bindings[port]; mapped {
			continue
		}
		out = append(out, port.Port())
	}
	return out
}

// sortedPorts 按端口号 + 协议稳定排序，保证生成文件可比对。
func sortedPorts[T any](m map[network.Port]T) []network.Port {
	ports := make([]network.Port, 0, len(m))
	for p := range m {
		ports = append(ports, p)
	}
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].Num() != ports[j].Num() {
			return ports[i].Num() < ports[j].Num()
		}
		return ports[i].Proto() < ports[j].Proto()
	})
	return ports
}
