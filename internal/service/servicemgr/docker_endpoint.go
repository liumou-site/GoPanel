// docker_endpoint.go 服务管理域的容器端点路由。
//
// 服务配置只保存容器名/ID，不能按「当前默认引擎」取客户端：引擎切到 LXC 后，
// 仍在 Docker 中运行的服务容器不应被判为丢失。这里优先用列表阶段登记的归属
// 索引，未登记时交给容器域按真实归属解析，最后才回退默认引擎。
package servicemgr

import (
	"strings"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"github.com/moby/moby/client"
)

// newDockerClientFor 按容器归属端点创建客户端。
func (s *Service) newDockerClientFor(nameOrID string) (*client.Client, error) {
	if endpoint := endpointForContainer(nameOrID); strings.Compare(endpoint, ``) != 0 {
		return containersvc.NewClientAt(endpoint)
	}
	if cli, target, err := containersvc.NewClientForContainer(nameOrID); err == nil {
		// 把解析结果纳入本地索引，后续同容器操作不再重复 inspect。
		containerEndpointMu.Lock()
		if strings.Compare(containerEndpoint[nameOrID], ``) == 0 {
			containerEndpoint[nameOrID] = target.Endpoint
		}
		containerEndpointMu.Unlock()
		return cli, nil
	}
	return s.newDockerClient()
}
