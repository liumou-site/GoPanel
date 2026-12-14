// image_build.go 镜像构建与漏洞扫描请求模型。
package container

// ImageBuildOptions 从宿主机目录构建镜像。
type ImageBuildOptions struct {
	// Endpoint 目标引擎端点；留空使用当前默认引擎。
	Endpoint string `json:"endpoint,omitempty"`
	// ContextPath 构建上下文目录（宿主机绝对路径，仅本地引擎可用）。
	ContextPath string `json:"context_path"`
	// Dockerfile 相对于上下文目录的 Dockerfile 路径，默认 Dockerfile。
	Dockerfile string `json:"dockerfile,omitempty"`
	// Tags 构建后的镜像标签，至少一个。
	Tags []string `json:"tags"`
	// BuildArgs 构建参数。
	BuildArgs []ImageBuildArg `json:"build_args,omitempty"`
	// NoCache 禁用构建缓存。
	NoCache bool `json:"no_cache"`
	// Pull 构建前拉取最新基础镜像。
	Pull bool `json:"pull"`
	// Target 多阶段构建的目标阶段。
	Target string `json:"target,omitempty"`
}

// ImageBuildArg 构建参数键值。
type ImageBuildArg struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ImageScanOptions 镜像漏洞扫描参数。
type ImageScanOptions struct {
	// Image 镜像引用（本地镜像名或缺省 latest 的仓库名）。
	Image string `json:"image"`
	// Endpoint 镜像所在引擎端点；留空使用当前默认引擎。
	Endpoint string `json:"endpoint,omitempty"`
	// Severities 关注的漏洞等级，默认 CRITICAL,HIGH。
	Severities []string `json:"severities,omitempty"`
}

// ImageScanSummary 扫描结果摘要（任务结束时写入任务结果）。
type ImageScanSummary struct {
	Image        string         `json:"image"`
	Scanner      string         `json:"scanner"`
	Critical     int            `json:"critical"`
	High         int            `json:"high"`
	Medium       int            `json:"medium"`
	Low          int            `json:"low"`
	Unknown      int            `json:"unknown"`
	Total        int            `json:"total"`
	TopFindings  []ImageFinding `json:"top_findings,omitempty"`
	Truncated    bool           `json:"truncated"`
	DatabaseInfo string         `json:"database_info,omitempty"`
}

// ImageFinding 单条漏洞。
type ImageFinding struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"`
	Package    string `json:"package"`
	Version    string `json:"version"`
	Fixed      string `json:"fixed_version,omitempty"`
	Title      string `json:"title,omitempty"`
	PrimaryURL string `json:"primary_url,omitempty"`
}
