// Package user 用户（gopanel_user）仓储。
//
// 密码算法使用 internal/auth（bcrypt，盐内嵌于哈希串，不再使用 Salt 列）。
package user

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// ErrAlreadyInstalled 库中已存在用户，安装向导只允许在空库上执行一次。
var ErrAlreadyInstalled = errors.New(`系统已存在管理员账号`)

// Repo 用户仓储。
type Repo struct{}

// New 创建用户仓储。
func New() *Repo { return &Repo{} }

// FounderExists 判断创始人用户名是否已被占用。
func (r *Repo) FounderExists(username string) (bool, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return false, err
	}
	var exists int64
	if err = dbx.Model(&ngingdata.User{}).Where(`username`, username).Count(&exists).Error; err != nil {
		return false, err
	}
	return exists > 0, nil
}

// AnyExists 是否存在任意用户（安装状态判定依据：创建过管理员即视为已初始化）。
func (r *Repo) AnyExists() (bool, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return false, err
	}
	var count int64
	if err = dbx.Model(&ngingdata.User{}).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateFounder 创建创始人账号（安装向导）：仅当库中尚无任何用户时允许。
//
// 建用户与绑定内置 admin 角色在同一事务内完成，并在事务内重新统计用户数：
// 并发首装请求只有一个能写入成功，其余返回 ErrAlreadyInstalled；
// 计数与插入的竞态由调用方进程内互斥（service/setup）串行化兜底。
func (r *Repo) CreateFounder(username, password string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return dbx.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&ngingdata.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrAlreadyInstalled
		}
		u := &ngingdata.User{
			Username: username,
			Password: hash,
			Disabled: `N`,
			Online:   `N`,
			Gender:   `secret`,
		}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		// 正式 RBAC：安装向导创建的首个账号自动绑定内置 admin 角色。
		// 本函数只允许在空库上执行（上面 count>0 已返回 ErrAlreadyInstalled），
		// 因此不存在「后续账号被授予 admin」的路径。
		return rbacrepo.New().AssignAdminByUserIDTx(tx, u.Id)
	})
}

// CreateAdmin 创建一个绑定内置 admin 角色的用户。
//
// 供命令行密码重置（-rp）的「目标用户不存在 → 自愈创建」路径使用：该路径在
// 宿主机 shell 内执行，调用方已具备最高权限，不受安装接口「空库才允许建管理员」
// 的限制；与 CreateFounder 的差异仅在不做空库校验。
func (r *Repo) CreateAdmin(username, password string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return dbx.Transaction(func(tx *gorm.DB) error {
		u := &ngingdata.User{
			Username: username,
			Password: hash,
			Disabled: `N`,
			Online:   `N`,
			Gender:   `secret`,
		}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		return rbacrepo.New().AssignAdminByUserIDTx(tx, u.Id)
	})
}

// GetByUsername 按用户名获取（登录校验用）。
func (r *Repo) GetByUsername(username string) (*ngingdata.User, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &ngingdata.User{}
	if err = dbx.Where(`username`, username).First(m).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// FirstUser 返回最早创建的用户（创始人，id 最小），密码重置等
// 管理命令行在未指定用户名时的默认目标。
func (r *Repo) FirstUser() (*ngingdata.User, error) {
	dbx, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	m := &ngingdata.User{}
	if err = dbx.Order(`id asc`).First(m).Error; err != nil {
		return nil, err
	}
	return m, nil
}

// CheckPassword 校验用户密码（bcrypt，非 bcrypt 格式的历史哈希一律拒绝）。
func (r *Repo) CheckPassword(u *ngingdata.User, raw string) bool {
	return auth.CheckPassword(raw, u.Password)
}

// UpdatePassword 更新用户密码并递增认证版本，使该用户所有旧会话与令牌立即失效。
func (r *Repo) UpdatePassword(u *ngingdata.User, newPassword string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err = dbx.Model(&ngingdata.User{}).Where(`id`, u.Id).Updates(map[string]any{
		`password`:     hash,
		`auth_version`: gorm.Expr(`auth_version + 1`),
	}).Error; err != nil {
		return err
	}
	u.Password = hash
	u.AuthVersion++
	auth.InvalidateUserState(u.Username)
	return nil
}

// AuthState 返回用户当前认证版本与是否禁用（认证中间件复核用）。
func (r *Repo) AuthState(username string) (authVersion uint, disabled bool, err error) {
	dbx, gerr := store.GetDB()
	if gerr != nil {
		return 0, false, gerr
	}
	var u ngingdata.User
	if err = dbx.Select(`id`, `disabled`, `auth_version`).Where(`username = ?`, username).First(&u).Error; err != nil {
		return 0, false, err
	}
	return u.AuthVersion, strings.EqualFold(u.Disabled, `Y`), nil
}

// BumpAuthVersion 递增指定用户的认证版本，用于禁用/强制下线。
func (r *Repo) BumpAuthVersion(username string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	if err := dbx.Model(&ngingdata.User{}).Where(`username = ?`, username).
		Update(`auth_version`, gorm.Expr(`auth_version + 1`)).Error; err != nil {
		return err
	}
	auth.InvalidateUserState(username)
	return nil
}
