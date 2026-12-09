// multi_endpoint_networks.go 多引擎网络列表聚合。
package container

// NetworkListResult 聚合网络列表：degraded 为本轮不可达的引擎端点。
type NetworkListResult struct {
	Items    []NetworkItem    `json:"items"`
	Degraded []DegradedTarget `json:"degraded,omitempty"`
}

// ListNetworksAggregated 聚合本机全部 Docker 兼容引擎的网络列表。
// endpoint 非空时只查该引擎；engine 为引擎类型筛选（docker/kiri/podman/nerdctl）。
func (s *Service) ListNetworksAggregated(endpoint, engine string) ([]NetworkItem, []DegradedTarget, error) {
	return aggregateInfraTargets(infraAggregateParams[NetworkItem]{svc: s, endpoint: endpoint, engine: engine, collect: listNetworksAtTarget, mark: markNetworkTarget})
}

// markNetworkTarget 给单端点结果打归属，供前端展示与写操作路由。
func markNetworkTarget(item *NetworkItem, target EngineTarget) {
	item.Engine = target.Kind
	item.Owner = target.Owner
	item.Endpoint = target.Endpoint
}
