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

// LXCBindPreviewOptions 预览一条目录绑定调整。
// Action 取 add（新增或切换读写）或 remove（移除）；切换读写复用 add 入参，
// 由后端按当前配置识别为 update。
type LXCBindPreviewOptions struct {
	Name     string `json:"name" binding:"required"`   // 容器名
	Action   string `json:"action" binding:"required"` // add / remove
	Source   string `json:"source" binding:"required"` // 宿主机目录
	Target   string `json:"target,omitempty"`          // 容器内路径（add 必填）
	ReadOnly bool   `json:"readonly,omitempty"`        // 是否只读（add 使用）
}

// LXCBindPreviewResult 目录绑定调整的只读预览结果。
type LXCBindPreviewResult struct {
	Name         string        `json:"name"`              // 容器名
	Action       string        `json:"action"`            // add / update / remove / nochange
	Current      *LXCBindMount `json:"current,omitempty"` // 当前绑定（已有绑定时返回）
	Desired      *LXCBindMount `json:"desired,omitempty"` // 调整后的目标绑定（移除时为空）
	WouldChange  bool          `json:"would_change"`      // 是否真的会改写配置
	WouldRestart bool          `json:"would_restart"`     // 确认后是否将重启运行中的容器
}
