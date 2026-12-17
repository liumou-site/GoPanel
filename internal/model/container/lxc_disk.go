// lxc_disk.go LXC 附加磁盘模型。
//
// 磁盘是宿主机目录卷：每个容器在 disk/<容器数字 ID>/<磁盘名> 下拥有独立
// 目录，挂载时通过 lxc.mount.entry 绑定到容器内路径。目录卷不做硬配额，
// 使用量按目录实际占用统计，容量受宿主机文件系统限制（与 PVE dir 存储一致）。
package container

// LabelLXCDiskDir 注入详情标签的容器磁盘所在目录。
const LabelLXCDiskDir = `gopanel.disk_dir`

// LXCDiskInfo LXC 附加磁盘视图。
type LXCDiskInfo struct {
	Name        string `json:"name"`         // 磁盘名
	Path        string `json:"path"`         // 宿主机目录
	Target      string `json:"target"`       // 容器内挂载路径；未挂载为空
	Attached    bool   `json:"attached"`     // 是否已写入 lxc.mount.entry
	UsedBytes   int64  `json:"used_bytes"`   // 目录实际占用
	CreatedUnix int64  `json:"created_unix"` // 创建时间
}

// LXCDiskCreateOptions 创建磁盘参数。
type LXCDiskCreateOptions struct {
	Name     string `json:"name" binding:"required"`      // 容器名
	DiskName string `json:"disk_name" binding:"required"` // 磁盘名
	Target   string `json:"target,omitempty"`             // 容器内挂载路径；空表示暂不挂载
}

// LXCDiskAttachOptions 挂载磁盘参数。
type LXCDiskAttachOptions struct {
	Name     string `json:"name" binding:"required"`      // 容器名
	DiskName string `json:"disk_name" binding:"required"` // 磁盘名
	Target   string `json:"target" binding:"required"`    // 容器内挂载路径
}

// LXCDiskDetachOptions 卸载磁盘参数。
type LXCDiskDetachOptions struct {
	Name     string `json:"name" binding:"required"`      // 容器名
	DiskName string `json:"disk_name" binding:"required"` // 磁盘名
}

// LXCDiskRemoveOptions 删除磁盘参数。
type LXCDiskRemoveOptions struct {
	Name     string `json:"name" binding:"required"`      // 容器名
	DiskName string `json:"disk_name" binding:"required"` // 磁盘名
}

// LXCDiskActionResult 磁盘变更结果。
type LXCDiskActionResult struct {
	Name      string      `json:"name"`
	Disk      LXCDiskInfo `json:"disk"`
	Restarted bool        `json:"restarted"` // 是否因配置变更重启过容器
}

// CreateDiskOptions 创建容器时一并创建的数据磁盘。
type CreateDiskOptions struct {
	Name   string `json:"name" binding:"required"` // 磁盘名
	Target string `json:"target,omitempty"`        // 容器内挂载路径；空表示暂不挂载
	Attach bool   `json:"attach,omitempty"`        // 是否立即挂载（Target 非空时生效）
}
