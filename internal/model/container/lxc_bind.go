// lxc_bind.go LXC 宿主机目录绑定挂载模型。
//
// 与面板管理的附加磁盘区分：附加磁盘固定落在 disk/<容器 ID>/<磁盘名>，
// 由面板负责创建和删除；绑定挂载只引用宿主机已有目录，面板不创建、不删除
// 源目录，只把 lxc.mount.entry 写入容器配置，行为与 docker -v 一致。
package container

// LXCBindMount 一条宿主机目录到容器路径的绑定挂载。
type LXCBindMount struct {
	Source   string `json:"source"`             // 宿主机目录（绝对路径）
	Target   string `json:"target"`             // 容器内挂载路径（绝对路径）
	ReadOnly bool   `json:"readonly,omitempty"` // 是否只读
}

// LXCBindMountAddOptions 修改容器配置：新增一条绑定挂载。
type LXCBindMountAddOptions struct {
	Name     string `json:"name" binding:"required"`   // 容器名
	Source   string `json:"source" binding:"required"` // 宿主机目录
	Target   string `json:"target" binding:"required"` // 容器内路径
	ReadOnly bool   `json:"readonly,omitempty"`        // 是否只读
}

// LXCBindMountRemoveOptions 修改容器配置：移除一条绑定挂载。
type LXCBindMountRemoveOptions struct {
	Name   string `json:"name" binding:"required"`   // 容器名
	Source string `json:"source" binding:"required"` // 宿主机目录（精确匹配）
}

// LXCBindMountActionResult 绑定挂载变更结果。
type LXCBindMountActionResult struct {
	Name      string       `json:"name"`
	Bind      LXCBindMount `json:"bind"`
	Restarted bool         `json:"restarted"` // 是否因配置变更重启过容器
}
