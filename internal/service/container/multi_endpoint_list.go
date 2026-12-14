// multi_endpoint_list.go 单端点容器列表拉取与状态解析。
package container

import (
	"strconv"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	"github.com/moby/moby/client"
)

// listContainersAt 查询单个端点的容器列表并按名称过滤。
func listContainersAt(target RuntimeTarget, all bool, status string) ([]ContainerItem, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := newClientAt(target.Endpoint)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	opts := client.ContainerListOptions{All: all}
	if strings.Compare(status, ``) != 0 {
		opts.Filters = client.Filters{}.Add(`status`, status)
	}
	response, err := cli.ContainerList(ctx, opts)
	if err != nil {
		return nil, err
	}
	items := make([]ContainerItem, 0, len(response.Items))
	for _, c := range response.Items {
		item := ContainerItem{
			ID: c.ID, Image: c.Image, State: string(c.State), Status: c.Status, Created: c.Created,
			HealthStatus: healthStatusFromText(c.Status),
		}
		if len(c.Names) > 0 {
			item.Name = strings.TrimPrefix(c.Names[0], `/`)
		}
		if v := c.Labels[`gopanel.id`]; strings.Compare(v, ``) != 0 {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				item.ContainerID = id
			}
		}
		item.CPUCores = parseOptionalInt(c.Labels[containerdata.LabelLXCCPUCores])
		item.MemoryBytes = parseOptionalI64(c.Labels[containerdata.LabelLXCMemoryBytes])
		item.MemorySwapBytes = parseOptionalI64(c.Labels[containerdata.LabelLXCMemorySwapBytes])
		item.Ports = portSummary(c.Ports)
		items = append(items, item)
	}
	return items, nil
}

// healthStatusFromText 从 Docker 列表的人类可读状态中提取健康检查状态。
// 形如 "Up 2 hours (healthy)" / "Up 1 minute (health: starting)"。
func healthStatusFromText(status string) string {
	lower := strings.ToLower(status)
	switch {
	case strings.Contains(lower, `(healthy)`):
		return `healthy`
	case strings.Contains(lower, `(unhealthy)`):
		return `unhealthy`
	case strings.Contains(lower, `health: starting`):
		return `starting`
	}
	return ``
}

// parseOptionalInt / parseOptionalI64 解析 LXC 资源标签；非法或空值返回 0。
func parseOptionalInt(v string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return n
}

func parseOptionalI64(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}
