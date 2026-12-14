// files.go 容器文件管理请求与响应模型。
package container

// ContainerFileEntry 容器内一个文件 / 目录条目。
type ContainerFileEntry struct {
	// Name 相对当前目录的名称。
	Name string `json:"name"`
	// Path 容器内绝对路径。
	Path string `json:"path"`
	// IsDir 是否为目录。
	IsDir bool `json:"is_dir"`
	// Size 文件大小（字节）。
	Size int64 `json:"size"`
	// Mode 权限位（如 0644）。
	Mode string `json:"mode"`
	// ModTime 修改时间（Unix 秒）。
	ModTime int64 `json:"mod_time"`
	// LinkTarget 符号链接目标（非链接为空）。
	LinkTarget string `json:"link_target,omitempty"`
}

// ContainerFileList 目录列表结果。
type ContainerFileList struct {
	// Path 当前目录绝对路径。
	Path    string               `json:"path"`
	Entries []ContainerFileEntry `json:"entries"`
}
