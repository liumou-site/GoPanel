// archive_options.go LXC 模板、克隆与导出的参数与结果类型。
package lxcapi

// CloneContainerOptions 克隆 LXC 容器的参数。
type CloneContainerOptions struct {
	// Name 源容器名。
	Name string `json:"name" binding:"required"`
	// NewName 新容器名。
	NewName string `json:"new_name" binding:"required"`
	// Start 克隆完成后立即启动新容器；默认 false，便于先改网络配置。
	Start bool `json:"start,omitempty"`
}

// CloneContainerResult 克隆结果。
type CloneContainerResult struct {
	Name        string   `json:"name"`
	NewName     string   `json:"new_name"`
	ContainerID int64    `json:"container_id"`
	RootfsType  string   `json:"rootfs_type"`
	Started     bool     `json:"started"`
	StartError  string   `json:"start_error,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

// TemplateContainerOptions 把运行中的容器制作为本地模板镜像。
type TemplateContainerOptions struct {
	// Name 源容器名。
	Name string `json:"name" binding:"required"`
	// TemplateName 新模板镜像名（保存为 local/<name>）。
	TemplateName string `json:"template_name" binding:"required"`
}

// TemplateContainerResult 模板制作结果。
type TemplateContainerResult struct {
	Image     ImageEntry `json:"image"`
	Restarted bool       `json:"restarted"`
}

// ExportContainerOptions 导出容器 rootfs 的参数。
type ExportContainerOptions struct {
	// Name 容器名。
	Name string `json:"name" binding:"required"`
}

// ExportContainerResult 导出镜像归档的落盘结果。
type ExportContainerResult struct {
	Name      string `json:"name"`
	Path      string `json:"-"`
	FileName  string `json:"file_name"`
	Size      int64  `json:"size"`
	Restarted bool   `json:"restarted"`
}
