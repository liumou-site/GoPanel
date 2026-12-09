// multi_endpoint_volumes.go 多引擎卷列表聚合。
package container

// VolumeListResult 聚合卷列表：degraded 为本轮不可达的引擎端点。
type VolumeListResult struct {
	Items    []VolumeItem     `json:"items"`
	Degraded []DegradedTarget `json:"degraded,omitempty"`
}

// ListVolumesAggregated 聚合本机全部 Docker 兼容引擎的卷列表。
// endpoint 非空时只查该引擎；engine 为引擎类型筛选（docker/kiri/podman/nerdctl）。
func (s *Service) ListVolumesAggregated(endpoint, engine string) ([]VolumeItem, []DegradedTarget, error) {
	return aggregateInfraTargets(infraAggregateParams[VolumeItem]{svc: s, endpoint: endpoint, engine: engine, collect: listVolumesAtTarget, mark: markVolumeTarget})
}

// markVolumeTarget 给单端点结果打归属，供前端展示与写操作路由。
func markVolumeTarget(item *VolumeItem, target EngineTarget) {
	item.Engine = target.Kind
	item.Owner = target.Owner
	item.Endpoint = target.Endpoint
}
