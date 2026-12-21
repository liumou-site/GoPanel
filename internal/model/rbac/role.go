// Package rbac RBAC 角色与授权策略模型。
//
// 与历史 webcore 的 gopanel_user_role* 表彻底分离：旧表在启动迁移时清理，
// 当前授权体系只使用 auth_role / auth_role_permission / auth_user_role。
package rbac

// Role 角色（auth_role）。
//
// Name 是授权主体标识（稳定机器名，如 admin / operator），Title 供界面展示；
// ParentID 指向父角色，Casbin 以 g(child, parent) 表达角色继承。
type Role struct {
	ID          uint   `gorm:"primaryKey;column:id" json:"id"`
	Name        string `gorm:"size:60;not null;uniqueIndex:idx_auth_role_name" json:"name"`
	Title       string `gorm:"size:80;not null;default:''" json:"title"`
	Description string `gorm:"size:255;not null;default:''" json:"description"`
	ParentID    uint   `gorm:"column:parent_id;not null;default:0" json:"parent_id"`
	Builtin     bool   `gorm:"not null;default:false" json:"builtin"`
	Created     uint   `gorm:"not null;default:0" json:"created"`
	Updated     uint   `gorm:"not null;default:0" json:"updated"`
}

// TableName 表名
func (Role) TableName() string { return `auth_role` }

// RolePermission 角色权限（auth_role_permission）。
//
// Resource 是资源域（如 container / database / rbac，* 表示全部），
// Action 是 read / write / *（读方法 GET/HEAD/OPTIONS 归一为 read）。
type RolePermission struct {
	RoleID   uint   `gorm:"primaryKey;column:role_id" json:"role_id"`
	Resource string `gorm:"primaryKey;column:resource;size:64" json:"resource"`
	Action   string `gorm:"primaryKey;column:action;size:16" json:"action"`
}

// TableName 表名
func (RolePermission) TableName() string { return `auth_role_permission` }

// UserRole 用户角色绑定（auth_user_role）。
type UserRole struct {
	UserID uint `gorm:"primaryKey;column:user_id" json:"user_id"`
	RoleID uint `gorm:"primaryKey;column:role_id" json:"role_id"`
}

// TableName 表名
func (UserRole) TableName() string { return `auth_user_role` }

// 动作常量：HTTP 方法只有读/写两类授权语义。
const (
	// ActionRead 只读动作（GET / HEAD / OPTIONS）
	ActionRead = `read`
	// ActionWrite 写动作（POST / PUT / PATCH / DELETE 等）
	ActionWrite = `write`
	// ActionAll 全部动作
	ActionAll = `*`
)

// ResourceAll 全部资源域。
const ResourceAll = `*`
