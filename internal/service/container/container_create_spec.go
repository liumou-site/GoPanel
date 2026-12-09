// container_create_spec.go 创建容器的入参校验与 Docker 配置组装（纯函数不触
// Docker，映射关系由单测覆盖）。字段语义对齐 docker create CLI：
// 端口 → PortBindings/ExposedPorts，挂载 → Binds（命名卷同语法），
// 网络 → NetworkMode + EndpointsConfig（含别名与固定 IP），资源 → Resources，
// 重启 → RestartPolicy（no = 不设置）。
package container

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// containerNamePattern Docker 容器名约束：字母数字开头，仅含字母数字 _ . -
var containerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// validateContainerCreateInput 创建容器的入参校验（先归一化再校验）。
func validateContainerCreateInput(in *ContainerCreateInput) error {
	normalizeContainerCreateInput(in)
	if strings.Compare(in.Name, ``) == 0 {
		return fmt.Errorf(`容器名不能为空`)
	}
	if len(in.Name) > containerNameMaxLen || !containerNamePattern.MatchString(in.Name) {
		return fmt.Errorf(`容器名不合法（字母数字开头，仅含字母数字 _ . -，最长 %d 字符）`, containerNameMaxLen)
	}
	if strings.Compare(strings.TrimSpace(in.Image), ``) == 0 {
		return fmt.Errorf(`镜像不能为空`)
	}
	if !containerRestartPolicies[in.Restart] {
		return fmt.Errorf(`重启策略不支持: %s`, in.Restart)
	}
	for i, p := range in.Ports {
		if n, err := strconv.Atoi(p.ContainerPort); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf(`第 %d 条端口映射的容器端口不合法: %q`, i+1, p.ContainerPort)
		}
		if strings.Compare(p.HostPort, ``) != 0 {
			if n, err := strconv.Atoi(p.HostPort); err != nil || n < 1 || n > 65535 {
				return fmt.Errorf(`第 %d 条端口映射的宿主端口不合法: %q`, i+1, p.HostPort)
			}
		}
	}
	for i, m := range in.Mounts {
		if strings.Compare(m.HostPath, ``) == 0 || strings.Compare(m.ContainerPath, ``) == 0 {
			return fmt.Errorf(`第 %d 条挂载的宿主路径与容器路径均不能为空`, i+1)
		}
		if strings.Compare(m.Mode, ``) != 0 && strings.Compare(m.Mode, `ro`) != 0 && strings.Compare(m.Mode, `rw`) != 0 {
			return fmt.Errorf(`第 %d 条挂载的权限仅支持 ro / rw`, i+1)
		}
	}
	for i, kv := range in.ExtraHosts {
		if strings.Compare(kv.Key, ``) != 0 && strings.Compare(kv.Value, ``) == 0 {
			return fmt.Errorf(`第 %d 条额外 hosts 缺少 IP`, i+1)
		}
	}
	return nil
}

// normalizeContainerCreateInput 归一化入参：去空白、协议默认 tcp、重启默认 no、
// 丢弃未填 Key 的环境变量 / 标签 / 额外 hosts 行。
func normalizeContainerCreateInput(in *ContainerCreateInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Image = strings.TrimSpace(in.Image)
	in.Network = strings.TrimSpace(in.Network)
	in.StaticIP = strings.TrimSpace(in.StaticIP)
	in.Hostname = strings.TrimSpace(in.Hostname)
	in.User = strings.TrimSpace(in.User)
	in.WorkingDir = strings.TrimSpace(in.WorkingDir)
	if strings.Compare(in.Restart, ``) == 0 {
		in.Restart = `no`
	}
	for i := range in.Ports {
		in.Ports[i].HostIP = strings.TrimSpace(in.Ports[i].HostIP)
		in.Ports[i].HostPort = strings.TrimSpace(in.Ports[i].HostPort)
		in.Ports[i].ContainerPort = strings.TrimSpace(in.Ports[i].ContainerPort)
		if strings.Compare(in.Ports[i].Protocol, ``) == 0 {
			in.Ports[i].Protocol = `tcp`
		}
		in.Ports[i].Protocol = strings.ToLower(in.Ports[i].Protocol)
	}
	in.Env = dropEmptyKV(in.Env)
	in.Labels = dropEmptyKV(in.Labels)
	in.ExtraHosts = dropEmptyKV(in.ExtraHosts)
}

// dropEmptyKV 丢弃 Key 为空（未填写）的键值对行。
func dropEmptyKV(list []ContainerCreateKV) []ContainerCreateKV {
	out := list[:0]
	for _, kv := range list {
		if strings.Compare(strings.TrimSpace(kv.Key), ``) != 0 {
			kv.Key = strings.TrimSpace(kv.Key)
			kv.Value = strings.TrimSpace(kv.Value)
			out = append(out, kv)
		}
	}
	return out
}

// buildContainerSpec 组装 Docker 创建参数（Config / HostConfig / NetworkingConfig）。
// netName / staticIP 为已校验的自定义网络与固定 IPv4（空 / 零值表示不指定，
// 静态地址写入 EndpointsConfig[netName].IPAMConfig.IPv4Address）。
func buildContainerSpec(in *ContainerCreateInput, netName string, staticIP netip.Addr) (
	*container.Config, *container.HostConfig, *network.NetworkingConfig, error,
) {
	config := &container.Config{
		Image:      in.Image,
		Cmd:        in.Cmd,
		Entrypoint: in.Entrypoint,
		WorkingDir: in.WorkingDir,
		User:       in.User,
		Hostname:   in.Hostname,
		Tty:        in.TTY,
		OpenStdin:  in.OpenStdin,
		Env:        kvToDockerList(in.Env, `=`),
		Labels:     kvToMap(in.Labels),
	}
	hostConf := &container.HostConfig{
		Binds:           mountBinds(in.Mounts),
		PortBindings:    network.PortMap{},
		PublishAllPorts: in.PublishAll,
		Privileged:      in.Privileged,
		AutoRemove:      in.AutoRemove,
		ExtraHosts:      kvToDockerList(in.ExtraHosts, `:`),
		Resources: container.Resources{
			CPUShares: in.CPUShares,
		},
	}
	if in.NanoCPUs > 0 {
		hostConf.NanoCPUs = int64(in.NanoCPUs * 1e9)
	}
	if in.MemoryMB > 0 {
		hostConf.Memory = int64(in.MemoryMB * 1024 * 1024)
	}
	if strings.Compare(in.Restart, `no`) != 0 {
		hostConf.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyMode(in.Restart)}
	}
	// 端口映射：显式映射写入 PortBindings 并声明 ExposedPorts（publish_all 时引擎自会暴露镜像声明的端口）
	if len(in.Ports) > 0 {
		config.ExposedPorts = network.PortSet{}
	}
	for _, p := range in.Ports {
		port, err := network.ParsePort(p.ContainerPort + `/` + p.Protocol)
		if err != nil {
			return nil, nil, nil, fmt.Errorf(`端口 %s 不合法: %v`, p.ContainerPort, err)
		}
		binding := network.PortBinding{HostPort: p.HostPort}
		if strings.Compare(p.HostIP, ``) != 0 {
			ip, err := netip.ParseAddr(p.HostIP)
			if err != nil {
				return nil, nil, nil, fmt.Errorf(`宿主 IP %s 不合法: %v`, p.HostIP, err)
			}
			binding.HostIP = ip
		}
		hostConf.PortBindings[port] = append(hostConf.PortBindings[port], binding)
		config.ExposedPorts[port] = struct{}{}
	}
	netName = strings.TrimSpace(netName)
	if strings.Compare(netName, ``) == 0 {
		return config, hostConf, nil, nil
	}
	hostConf.NetworkMode = container.NetworkMode(netName)
	endpoint := &network.EndpointSettings{Aliases: nonEmptyStrings(in.Aliases)}
	// 固定 IP：只有指定自定义网络时才有意义，地址由调用方 inspect 校验后传入
	if staticIP.IsValid() {
		endpoint.IPAMConfig = &network.EndpointIPAMConfig{IPv4Address: staticIP}
	}
	return config, hostConf, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{netName: endpoint},
	}, nil
}

// kvToDockerList 键值对转 Docker 列表形态（env 用 =、extraHosts 用 : 连接）。
func kvToDockerList(list []ContainerCreateKV, sep string) []string {
	out := make([]string, 0, len(list))
	for _, kv := range list {
		out = append(out, kv.Key+sep+kv.Value)
	}
	return out
}

// kvToMap 键值对转标签 map。
func kvToMap(list []ContainerCreateKV) map[string]string {
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]string, len(list))
	for _, kv := range list {
		out[kv.Key] = kv.Value
	}
	return out
}

// mountBinds 挂载列表转 Binds 语法（host:container[:mode]，命名卷同语法）。
func mountBinds(mounts []ContainerCreateMount) []string {
	if len(mounts) == 0 {
		return nil
	}
	out := make([]string, 0, len(mounts))
	for _, m := range mounts {
		bind := m.HostPath + `:` + m.ContainerPath
		if strings.Compare(m.Mode, ``) != 0 {
			bind += `:` + m.Mode
		}
		out = append(out, bind)
	}
	return out
}

// nonEmptyStrings 过滤空串。
func nonEmptyStrings(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if strings.Compare(strings.TrimSpace(s), ``) != 0 {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}
