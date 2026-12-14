// remote_engine.go 远程容器引擎的显式纳管实体。
//
// 远程端点只接受 tcp://主机:端口；面板不保存用户名密码，TLS 由远端自行处理。
package container

// RemoteEngine 一个远程容器引擎端点。
type RemoteEngine struct {
	Label    string           `json:"label"`         // 展示名（管理员自定义）
	Kind     string           `json:"kind"`          // 引擎类型：docker / kiri / podman / nerdctl / lxc
	Endpoint string           `json:"endpoint"`      // Docker Engine API 兼容的 tcp 端点
	TLS      *RemoteEngineTLS `json:"tls,omitempty"` // 可选 TLS / mTLS 配置
}

// RemoteEngineTLS 远程引擎的 TLS / mTLS 客户端配置。
//
// 证书文件读取面板所在宿主机的绝对路径；不保存私钥内容，只保存路径，
// 避免密钥落进 KV 表。Enabled=false 时按明文 tcp 连接。
type RemoteEngineTLS struct {
	// Enabled 是否启用 TLS。
	Enabled bool `json:"enabled"`
	// CAFile 服务端 CA 证书路径；留空使用系统根证书。
	CAFile string `json:"ca_file,omitempty"`
	// CertFile 客户端证书路径（mTLS）。
	CertFile string `json:"cert_file,omitempty"`
	// KeyFile 客户端私钥路径（mTLS）。
	KeyFile string `json:"key_file,omitempty"`
	// ServerName 证书校验使用的服务端名称；留空取端点主机名。
	ServerName string `json:"server_name,omitempty"`
	// InsecureSkipVerify 跳过服务端证书校验（仅排障用，默认 false）。
	InsecureSkipVerify bool `json:"insecure_skip_verify,omitempty"`
}

// RemoteEngines 显式纳管的远程引擎列表（KV 持久化）。
type RemoteEngines struct {
	Engines   []RemoteEngine `json:"engines"`
	UpdatedAt int64          `json:"updated_at"`
}
