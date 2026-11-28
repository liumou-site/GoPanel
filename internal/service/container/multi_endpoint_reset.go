package container

// ResetContainerRouting 引擎切换后清空容器归属索引（下个列表请求重建）。
func ResetContainerRouting() { resetContainerEndpointIndex() }
