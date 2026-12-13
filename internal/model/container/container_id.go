// container_id.go 容器面板数字 ID 的持久化模型。
package container

// ContainerIDStart 容器数字 ID 起始值。
const ContainerIDStart int64 = 100

// ContainerIDStateFile 容器数字 ID 映射文件名（位于 LXC 数据根目录）。
const ContainerIDStateFile = `.gopanel-container-ids.json`

// ContainerIDState 容器名到数字 ID 的持久化状态。
//
// NextID 是自增水位，只增不减；删除容器时移除 IDs 中的名称，但不回退
// NextID，避免已用 ID 被复用。名称可重命名，重命名时迁移 key，ID 不变。
type ContainerIDState struct {
	NextID int64            `json:"next_id"`
	IDs    map[string]int64 `json:"ids"`
}

// NewContainerIDState 返回从 100 开始的空状态。
func NewContainerIDState() ContainerIDState {
	return ContainerIDState{NextID: ContainerIDStart, IDs: map[string]int64{}}
}
