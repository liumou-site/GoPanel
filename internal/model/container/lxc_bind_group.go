// lxc_bind_group.go LXC 宿主机目录绑定组模型。
//
// 绑定组是一套独立的绑定配置集合，可被不同容器在创建或编辑目录绑定时
// 一次导入。组本身只是模板：应用到容器时把条目复制成容器配置，后续修改组
// 不会反向影响已创建的容器。
package container

import "time"

// 绑定组表名。
const (
	LXCBindGroupTable     = `container_lxc_bind_group`
	LXCBindGroupItemTable = `container_lxc_bind_group_item`
)

// LXCBindGroup 一套可复用的宿主机目录绑定配置。
type LXCBindGroup struct {
	ID          uint               `gorm:"primaryKey" json:"id"`
	Name        string             `gorm:"size:64;not null;uniqueIndex" json:"name"`
	Description string             `gorm:"size:255" json:"description,omitempty"`
	Items       []LXCBindGroupItem `gorm:"-" json:"binds"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

// TableName 实现 gorm 表名接口。
func (LXCBindGroup) TableName() string { return LXCBindGroupTable }

// LXCBindGroupItem 绑定组中的一条宿主机目录到容器路径的配置。
type LXCBindGroupItem struct {
	ID       uint   `gorm:"primaryKey" json:"-"`
	GroupID  uint   `gorm:"index;not null" json:"-"`
	Sort     int    `gorm:"column:sort;not null;default:0" json:"-"`
	Source   string `gorm:"size:1024;not null" json:"source"`
	Target   string `gorm:"size:1024;not null" json:"target"`
	ReadOnly bool   `gorm:"not null;default:false" json:"readonly,omitempty"`
}

// TableName 实现 gorm 表名接口。
func (LXCBindGroupItem) TableName() string { return LXCBindGroupItemTable }

// LXCBindGroupSaveOptions 新建或更新绑定组参数。
type LXCBindGroupSaveOptions struct {
	ID          uint           `json:"id,omitempty"` // 0 表示新建
	Name        string         `json:"name" binding:"required"`
	Description string         `json:"description,omitempty"`
	Binds       []LXCBindMount `json:"binds" binding:"required"`
}

// LXCBindGroupRemoveOptions 删除绑定组参数。
type LXCBindGroupRemoveOptions struct {
	ID uint `json:"id" binding:"required"`
}

// LXCBindGroupApplyOptions 把绑定组应用到指定容器。
type LXCBindGroupApplyOptions struct {
	Name    string `json:"name" binding:"required"`     // 容器名
	GroupID uint   `json:"group_id" binding:"required"` // 绑定组 ID
}

// LXCBindGroupApplyResult 绑定组应用结果。
//
// 应用只复制配置：Added 为新挂载，Updated 为同源同目标但读写模式变化，
// Skipped 为容器上已存在且完全一致的条目。
type LXCBindGroupApplyResult struct {
	Name      string         `json:"name"`
	GroupID   uint           `json:"group_id"`
	GroupName string         `json:"group_name"`
	Added     []LXCBindMount `json:"added"`
	Updated   []LXCBindMount `json:"updated"`
	Skipped   []LXCBindMount `json:"skipped"`
	Restarted bool           `json:"restarted"`
}

// LXCBindGroupApplyPreviewResult 绑定组应用的只读预览结果。
// RemoveSources 为更新模式时需要先移除旧配置行的宿主机目录。
type LXCBindGroupApplyPreviewResult struct {
	Name          string         `json:"name"`
	GroupID       uint           `json:"group_id"`
	GroupName     string         `json:"group_name"`
	Added         []LXCBindMount `json:"added"`
	Updated       []LXCBindMount `json:"updated"`
	Skipped       []LXCBindMount `json:"skipped"`
	RemoveSources []string       `json:"remove_sources"`
	WouldChange   bool           `json:"would_change"`
	WouldRestart  bool           `json:"would_restart"`
}
