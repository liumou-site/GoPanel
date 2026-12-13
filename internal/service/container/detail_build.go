// detail_build.go 把 Docker Inspect 结果转换为详情视图（纯函数，便于单测）。
package container

import (
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/network"
)

// containerIDFromLabels 读取 LXC 适配层写入的面板数字 ID。
func containerIDFromLabels(labels map[string]string) int64 {
	id, err := strconv.ParseInt(labels[`gopanel.id`], 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// buildContainerDetail 由 inspect 结果构造容器详情视图。
func buildContainerDetail(c *container.InspectResponse) *ContainerDetail {
	if c == nil {
		return &ContainerDetail{}
	}
	d := &ContainerDetail{
		ID:           c.ID,
		Name:         strings.TrimPrefix(c.Name, `/`),
		Image:        configImage(c),
		ImageID:      c.Image,
		Created:      c.Created,
		RestartCount: c.RestartCount,
		Platform:     c.Platform,
		Mounts:       buildMounts(c.Mounts),
	}
	if st := c.State; st != nil {
		d.State = string(st.Status)
		d.Running = st.Running
		d.ExitCode = st.ExitCode
		d.StartedAt = st.StartedAt
		d.FinishedAt = st.FinishedAt
	}
	if cfg := c.Config; cfg != nil {
		d.Hostname = cfg.Hostname
		d.WorkingDir = cfg.WorkingDir
		d.User = cfg.User
		d.Env = append([]string{}, cfg.Env...)
		d.Labels = kvStrings(cfg.Labels)
		d.ContainerID = containerIDFromLabels(cfg.Labels)
		d.StartOnBoot = parseIntLabel(cfg.Labels[containerdata.LabelLXCStartOnBoot]) > 0
		d.StartOrder = parseIntLabel(cfg.Labels[containerdata.LabelLXCStartOrder])
		d.Entrypoint = joinSlice(cfg.Entrypoint)
		d.Cmd = joinSlice(cfg.Cmd)
	}
	if hc := c.HostConfig; hc != nil {
		d.Privileged = hc.Privileged
		d.RestartPolicy = string(hc.RestartPolicy.Name)
		d.NetworkMode = string(hc.NetworkMode)
		d.Resources = buildResourceSpec(cfgLabels(c), hc)
	} else {
		d.Resources = buildResourceSpec(cfgLabels(c), nil)
	}
	if ns := c.NetworkSettings; ns != nil {
		d.Ports = buildPortMappings(ns.Ports)
		d.Networks = buildNetworkEndpoints(ns.Networks)
	}
	return d
}

// buildResourceSpec 优先读取 LXC 适配层写入的资源标签，再回退 Docker HostConfig。
func buildResourceSpec(labels map[string]string, hc *container.HostConfig) ContainerResourceSpec {
	spec := ContainerResourceSpec{}
	if labels != nil {
		spec.CPUCores = parseIntLabel(labels[containerdata.LabelLXCCPUCores])
		spec.MemoryBytes = parseI64Label(labels[containerdata.LabelLXCMemoryBytes])
		spec.MemorySwapBytes = parseI64Label(labels[containerdata.LabelLXCMemorySwapBytes])
	}
	if hc != nil {
		if spec.CPUCores == 0 && hc.NanoCPUs > 0 {
			spec.CPUCores = int(hc.NanoCPUs / 1e9)
		}
		if spec.MemoryBytes == 0 {
			spec.MemoryBytes = hc.Memory
		}
		if spec.MemorySwapBytes == 0 {
			spec.MemorySwapBytes = hc.MemorySwap
		}
	}
	return spec
}

func cfgLabels(c *container.InspectResponse) map[string]string {
	if c == nil || c.Config == nil {
		return nil
	}
	return c.Config.Labels
}

func parseIntLabel(v string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return n
}

func parseI64Label(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}

// configImage 取容器使用的镜像名（Config 缺失时返回空串）。
func configImage(c *container.InspectResponse) string {
	if c.Config == nil {
		return ``
	}
	return c.Config.Image
}

// kvStrings 把 map 渲染为排序后的 KEY=VALUE 列表（详情页只读展示）。
func kvStrings(m map[string]string) []string {
	if len(m) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+`=`+v)
	}
	sort.Strings(out)
	return out
}

// buildMounts 转换容器挂载（inspect 的 Mounts 已含类型 / 来源 / 目标 / 可写标志）。
func buildMounts(specs []container.MountPoint) []ContainerMount {
	out := make([]ContainerMount, 0, len(specs))
	for i := range specs {
		m := &specs[i]
		out = append(out, ContainerMount{
			Type:        string(m.Type),
			Name:        m.Name,
			Source:      m.Source,
			Destination: m.Destination,
			Mode:        m.Mode,
			RW:          m.RW,
		})
	}
	return out
}

// buildPortMappings 展开端口映射（网络端口表随协议分组，需逐条摊平）。
func buildPortMappings(ports network.PortMap) []ContainerPortMapping {
	out := []ContainerPortMapping{}
	for _, port := range sortedPorts(ports) {
		bindings := ports[port]
		if len(bindings) == 0 {
			out = append(out, portFromKey(port, nil))
			continue
		}
		for i := range bindings {
			out = append(out, portFromKey(port, &bindings[i]))
		}
	}
	return out
}

// portFromKey 由端口（含协议）与可选绑定构造映射项。
func portFromKey(port network.Port, binding *network.PortBinding) ContainerPortMapping {
	item := ContainerPortMapping{
		PrivatePort: port.Num(),
		Type:        string(port.Proto()),
	}
	if binding == nil {
		return item
	}
	if binding.HostIP.IsValid() {
		item.IP = binding.HostIP.String()
	}
	item.PublicPort = parsePortNumber(binding.HostPort)
	return item
}

// parsePortNumber 把宿主端口字符串解析为数字（空串或非法值返回 0）。
func parsePortNumber(v string) uint16 {
	v = strings.TrimSpace(v)
	if strings.Compare(v, ``) == 0 {
		return 0
	}
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 65535 {
			return 0
		}
	}
	return uint16(n)
}

// buildNetworkEndpoints 摊平容器加入的网络端点。
func buildNetworkEndpoints(nets map[string]*network.EndpointSettings) []ContainerNetworkEndpoint {
	if len(nets) == 0 {
		return []ContainerNetworkEndpoint{}
	}
	names := make([]string, 0, len(nets))
	for name := range nets {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]ContainerNetworkEndpoint, 0, len(names))
	for _, name := range names {
		ep := nets[name]
		if ep == nil {
			out = append(out, ContainerNetworkEndpoint{Name: name})
			continue
		}
		out = append(out, ContainerNetworkEndpoint{
			Name:        name,
			NetworkID:   ep.NetworkID,
			IPAddress:   addrString(ep.IPAddress),
			Gateway:     addrString(ep.Gateway),
			MacAddress:  ep.MacAddress.String(),
			IPPrefixLen: ep.IPPrefixLen,
			Aliases:     append([]string{}, ep.Aliases...),
		})
	}
	return out
}

// addrString 输出 netip.Addr 文本（无效地址返回空串）。
func addrString(addr netip.Addr) string {
	if !addr.IsValid() {
		return ``
	}
	return addr.String()
}

// formatTime 把 time.Time 渲染为 RFC3339（零值返回空串）。
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ``
	}
	return t.Format(time.RFC3339)
}

// buildImageDetail 由镜像 inspect 结果构造镜像详情视图。
func buildImageDetail(res *image.InspectResponse) *ImageDetail {
	if res == nil {
		return &ImageDetail{}
	}
	d := &ImageDetail{
		ID:           res.ID,
		Tags:         append([]string{}, res.RepoTags...),
		Digests:      append([]string{}, res.RepoDigests...),
		SizeBytes:    res.Size,
		Created:      res.Created,
		Architecture: res.Architecture,
		Variant:      res.Variant,
		OS:           res.Os,
		OSVersion:    res.OsVersion,
		Author:       res.Author,
		Comment:      res.Comment,
		LastTagTime:  formatTime(res.Metadata.LastTagTime),
	}
	if cfg := res.Config; cfg != nil {
		d.Entrypoint = joinSlice(cfg.Entrypoint)
		d.Cmd = joinSlice(cfg.Cmd)
		d.WorkingDir = cfg.WorkingDir
		d.User = cfg.User
		d.Env = append([]string{}, cfg.Env...)
		d.Labels = kvStrings(cfg.Labels)
		d.ExposedPorts = keySet(cfg.ExposedPorts)
		d.Volumes = keySet(cfg.Volumes)
	}
	return d
}

// keySet 把 struct{} 集合的键渲染为排序后的字符串列表。
func keySet(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
