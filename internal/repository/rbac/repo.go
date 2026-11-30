// Package rbac RBAC 持久化：角色、角色权限与用户角色绑定。
//
// 该包只做数据库读写，不持有 Casbin 执行器；策略装载与授权判定在
// internal/service/rbac，避免仓储层依赖鉴权实现。
package rbac

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

const (
	// AdminRoleName 内置管理员角色名（安装向导创建的首个账号自动加入）
	AdminRoleName = `admin`
	// AdminRoleTitle 管理员角色展示名
	AdminRoleTitle = `系统管理员`
)

var (
	// ErrRoleNotFound 角色不存在
	ErrRoleNotFound = errors.New(`角色不存在`)
	// ErrBuiltinRole 内置角色不允许删除
	ErrBuiltinRole = errors.New(`内置角色不允许删除`)
)

// Repo RBAC 仓储。
type Repo struct{}

// New 创建 RBAC 仓储。
func New() *Repo { return &Repo{} }

// EnsureAdminRole 确保内置 admin 角色及其全量权限存在，返回角色记录。
func (r *Repo) EnsureAdminRole() (*rbacdata.Role, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var role rbacdata.Role
	err = dbx.Where(`name = ?`, AdminRoleName).First(&role).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		now := uint(time.Now().Unix()) // #nosec G115 -- Unix 时间戳在可预见未来为正
		role = rbacdata.Role{
			Name: AdminRoleName, Title: AdminRoleTitle,
			Description: `内置管理员：拥有全部资源域读写权限`,
			Builtin:     true, Created: now, Updated: now,
		}
		if err = dbx.Create(&role).Error; err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	// 内置管理员必须始终拥有全量权限；缺行补齐，误删后下次启动自愈。
	var count int64
	if err = dbx.Model(&rbacdata.RolePermission{}).
		Where(`role_id = ? AND resource = ? AND action = ?`, role.ID, rbacdata.ResourceAll, rbacdata.ActionAll).
		Count(&count).Error; err != nil {
		return nil, err
	}
	if count == 0 {
		if err = dbx.Create(&rbacdata.RolePermission{
			RoleID: role.ID, Resource: rbacdata.ResourceAll, Action: rbacdata.ActionAll,
		}).Error; err != nil {
			return nil, err
		}
	}
	return &role, nil
}

// AssignAdminByUsername 把指定用户加入内置管理员角色（幂等）。
func (r *Repo) AssignAdminByUsername(username string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	var userID uint
	if err = dbx.Table(`nging_user`).Select(`id`).Where(`username = ?`, username).Scan(&userID).Error; err != nil {
		return err
	}
	if userID == 0 {
		return fmt.Errorf(`用户不存在: %s`, username)
	}
	return r.AssignAdminByUserID(userID)
}

// AssignAdminByUserID 把指定用户加入内置管理员角色（幂等）。
func (r *Repo) AssignAdminByUserID(userID uint) error {
	role, err := r.EnsureAdminRole()
	if err != nil {
		return err
	}
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	var count int64
	if err = dbx.Model(&rbacdata.UserRole{}).
		Where(`user_id = ? AND role_id = ?`, userID, role.ID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return dbx.Create(&rbacdata.UserRole{UserID: userID, RoleID: role.ID}).Error
}

// AssignUnassignedUsersToAdmin 给尚未绑定任何角色的存量用户补管理员角色。
//
// 正式 RBAC 下没有角色的账号会被拒绝访问；升级后的存量账号若因历史原因
// 没有 auth_user_role 记录，必须先落到 admin，否则升级即锁死。返回补绑人数。
func (r *Repo) AssignUnassignedUsersToAdmin() (int, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return 0, err
	}
	var userIDs []uint
	if err = dbx.Table(`nging_user`).Select(`id`).Order(`id ASC`).Pluck(`id`, &userIDs).Error; err != nil {
		return 0, err
	}
	assigned := 0
	for _, id := range userIDs {
		var count int64
		if err = dbx.Model(&rbacdata.UserRole{}).Where(`user_id = ?`, id).Count(&count).Error; err != nil {
			return assigned, err
		}
		if count > 0 {
			continue
		}
		if err = r.AssignAdminByUserID(id); err != nil {
			return assigned, err
		}
		assigned++
	}
	return assigned, nil
}

// RoleNamesForUser 返回用户名当前拥有的角色名（按角色 ID 升序）。
// 仅用于展示类场景（/user/info）；授权判定必须走 RoleNamesForUserID。
func (r *Repo) RoleNamesForUser(username string) ([]string, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var names []string
	err = dbx.Table(`auth_role AS r`).
		Select(`r.name`).
		Joins(`JOIN auth_user_role AS ur ON ur.role_id = r.id`).
		Joins(`JOIN nging_user AS u ON u.id = ur.user_id`).
		Where(`u.username = ?`, username).
		Order(`r.id ASC`).
		Pluck(`r.name`, &names).Error
	if err != nil {
		return nil, err
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}

// RolePolicy 策略装载行：角色名 + 资源域 + 动作。
type RolePolicy struct {
	RoleName string
	Resource string
	Action   string
}

// RoleGroup 角色继承行：子角色 → 父角色。
type RoleGroup struct {
	Child  string
	Parent string
}

// LoadPolicies 读取全部角色权限规则。
func (r *Repo) LoadPolicies() ([]RolePolicy, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []RolePolicy
	err = dbx.Table(`auth_role_permission AS p`).
		Select(`r.name AS role_name, p.resource AS resource, p.action AS action`).
		Joins(`JOIN auth_role AS r ON r.id = p.role_id`).
		Scan(&rows).Error
	return rows, err
}

// LoadRoleGroups 读取全部角色继承关系。
func (r *Repo) LoadRoleGroups() ([]RoleGroup, error) {
	var rows []RoleGroup
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	err = dbx.Table(`auth_role AS child`).
		Select(`child.name AS child, parent.name AS parent`).
		Joins(`JOIN auth_role AS parent ON parent.id = child.parent_id`).
		Where(`child.parent_id > 0`).
		Scan(&rows).Error
	return rows, err
}

// AllRoles 返回全部角色，按 ID 升序。
func (r *Repo) AllRoles() ([]rbacdata.Role, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var roles []rbacdata.Role
	err = dbx.Order(`id ASC`).Find(&roles).Error
	return roles, err
}

// RoleByID 按 ID 查询角色。
func (r *Repo) RoleByID(id uint) (*rbacdata.Role, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var role rbacdata.Role
	if err = dbx.Where(`id = ?`, id).First(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}
	return &role, nil
}

// PermissionsByRole 返回角色权限，按资源/动作排序。
func (r *Repo) PermissionsByRole(roleID uint) ([]rbacdata.RolePermission, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var out []rbacdata.RolePermission
	err = dbx.Where(`role_id = ?`, roleID).Order(`resource ASC, action ASC`).Find(&out).Error
	return out, err
}

// UserRoles 返回用户角色绑定。
func (r *Repo) UserRoles(userID uint) ([]rbacdata.UserRole, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var out []rbacdata.UserRole
	err = dbx.Where(`user_id = ?`, userID).Find(&out).Error
	return out, err
}
