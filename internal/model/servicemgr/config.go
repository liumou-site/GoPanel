// config.go 服务运行方式、容器挂载与配置信息相关结构体。
package servicemgr

// 运行方式取值（ConfigInfo.Mode / Status.RunMode）。
const (
	// ModeNative 原生运行（systemd / 裸机进程）
	ModeNative = `native`
	// ModeDocker 以 Docker 容器运行
	ModeDocker = `docker`
)

// ContainerInfo 服务容器信息（服务以容器运行时返回）。
type ContainerInfo struct {
	ID            string      `json:"id"`             // 容器 ID
	Name          string      `json:"name"`           // 容器名
	Image         string      `json:"image"`          // 镜像名
	State         string      `json:"state"`          // 容器状态（running/exited 等）
	Status        string      `json:"status"`         // 人类可读状态描述
	HostNetwork   bool        `json:"host_network"`   // 是否 host 网络模式
	RestartPolicy string      `json:"restart_policy"` // 容器重启策略（always/unless-stopped/on-failure/no）
	Mounts        []MountInfo `json:"mounts"`         // 挂载列表（含宿主机映射）
}

// MountInfo 容器挂载项。
type MountInfo struct {
	Type        string `json:"type"`        // bind / volume / tmpfs
	Source      string `json:"source"`      // 宿主机源路径（volume 为卷数据目录）
	Destination string `json:"destination"` // 容器内挂载点
	RW          bool   `json:"rw"`          // 是否可写
}

// ConfigInfo 服务配置总览。
type ConfigInfo struct {
	Mode     string       `json:"mode"`      // native / docker
	Files    []ConfigFile `json:"files"`     // 主配置文件清单
	SiteDirs []ConfigDir  `json:"site_dirs"` // 站点配置目录
	Sites    []SiteInfo   `json:"sites"`     // 解析出的站点数据
}

// ConfigFile 主配置文件探测结果。
type ConfigFile struct {
	Path        string `json:"path"`        // 容器/宿主机内逻辑路径
	HostPath    string `json:"host_path"`   // 映射后的宿主机路径（原生模式同 Path）
	Description string `json:"description"` // 用途说明
	Available   bool   `json:"available"`   // 宿主机路径是否可读
	ReadVia     string `json:"read_via"`    // native / bind / volume / docker_api
}

// ConfigDir 站点配置目录探测结果。
type ConfigDir struct {
	Path     string   `json:"path"`      // 容器/宿主机内逻辑路径
	HostPath string   `json:"host_path"` // 映射后的宿主机路径
	Files    []string `json:"files"`     // 目录内站点配置文件名
}

// SiteInfo 从配置中解析出的站点数据（跨 nginx/caddy 统一结构）。
type SiteInfo struct {
	Domains   []string `json:"domains"`   // 站点域名
	Listen    []string `json:"listen"`    // 监听端口
	Roots     []string `json:"roots"`     // 站点根目录
	Upstreams []string `json:"upstreams"` // 反向代理后端地址
	Source    string   `json:"source"`    // 来源配置文件路径
}

// FileContent 配置文件内容（按需读取接口返回）。
type FileContent struct {
	Path      string `json:"path"`      // 请求的逻辑路径
	HostPath  string `json:"host_path"` // 实际读取的宿主机路径
	ReadVia   string `json:"read_via"`  // native / bind / volume / docker_api
	Content   string `json:"content"`   // 文件内容
	Truncated bool   `json:"truncated"` // 是否因超长被截断
}
