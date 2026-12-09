// remote_engine.go 远程容器引擎的显式纳管实体。
//
// 远程端点只接受 tcp://主机:端口；面板不保存用户名密码，TLS 由远端自行处理。
package container

// RemoteEngine 一个远程容器引擎端点。
type RemoteEngine struct {
	Label    string `json:"label"`    // 展示名（管理员自定义）
	Kind     string `json:"kind"`     // 引擎类型：docker / kiri / podman / nerdctl / lxc
	Endpoint string `json:"endpoint"` // Docker Engine API 兼容的 tcp 端点
}

// RemoteEngines 显式纳管的远程引擎列表（KV 持久化）。
type RemoteEngines struct {
	Engines   []RemoteEngine `json:"engines"`
	UpdatedAt int64          `json:"updated_at"`
}
