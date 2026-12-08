// kiri_config.go Kiri 引擎自身配置（~/.kiri/daemon.json 中由面板管理的字段）。
package container

// KiriConfig 面板可管理的 Kiri daemon 配置项。
// Kiri 不读取 Docker 的 daemon.json，且引擎 API 不能改这些设置，
// 因此面板直接读写 daemon 服务 HOME 下的 ~/.kiri/daemon.json（Kiri 自动热加载）。
type KiriConfig struct {
	// RegistryMirrors 镜像加速地址列表（对应 registry-mirrors）。
	RegistryMirrors []string `json:"registry_mirrors"`
	// InsecureRegistries 允许明文 HTTP 的仓库地址或私有网段（对应 insecure-registries）。
	InsecureRegistries []string `json:"insecure_registries"`
	// SecurityPolicy 镜像拉取安全策略：strict（严格，不自动放宽）或 compatible（兼容，自动放行跳转主机）。
	// Kiri 本身没有独立的安全策略字段，面板用该策略决定拉取失败时是否自动把 HTTPS→HTTP 跳转主机写入 insecure-registries。
	SecurityPolicy string `json:"security_policy"`
	// Path 实际读写的配置文件路径，便于界面核对。
	Path string `json:"path"`
}

// SaveKiriConfigRequest 保存 Kiri 配置的请求体。
type SaveKiriConfigRequest struct {
	RegistryMirrors    []string `json:"registry_mirrors"`
	InsecureRegistries []string `json:"insecure_registries"`
	// SecurityPolicy 留空表示沿用当前策略；可选 strict / compatible。
	SecurityPolicy string `json:"security_policy"`
}
