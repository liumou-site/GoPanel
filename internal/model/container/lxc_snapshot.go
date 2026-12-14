// lxc_snapshot.go LXC 快照列表与操作模型。
package container

// LXCSnapshot 一个 LXC 快照。
type LXCSnapshot struct {
	// Name 快照名（snap0 / snap1…）。
	Name string `json:"name"`
	// CreatedAt 创建时间原文（lxc-snapshot 输出中的时间，可能为空）。
	CreatedAt string `json:"created_at,omitempty"`
	// Comment 快照注释（当前实现不写入注释）。
	Comment string `json:"comment,omitempty"`
}

// LXCSnapshotAction 快照创建 / 恢复 / 删除请求。
type LXCSnapshotAction struct {
	// Container 容器名（LXC 引擎使用容器名作为 ID）。
	Container string `json:"container"`
	// Name 快照名；创建时为空。
	Name string `json:"name,omitempty"`
}
