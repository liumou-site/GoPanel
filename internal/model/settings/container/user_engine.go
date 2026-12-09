// user_engine.go 用户级（非 root）容器引擎的显式纳管实体。
//
// 面板不负责创建系统用户：Owner 只能取自宿主机已有用户（/etc/passwd），
// 端点由面板按约定推导（Kiri → <home>/.kiri/run/docker.sock，
// Podman → /run/user/<uid>/podman/podman.sock）。
package container

// UserEngine 一个用户级引擎端点。
type UserEngine struct {
	Kind     string `json:"kind"`     // 引擎类型：kiri / podman
	Owner    string `json:"owner"`    // 所属系统用户名
	Endpoint string `json:"endpoint"` // Docker Engine API 兼容端点
}

// UserEngines 显式纳管的用户级引擎列表（KV 持久化）。
type UserEngines struct {
	Engines   []UserEngine `json:"engines"`
	UpdatedAt int64        `json:"updated_at"`
}
