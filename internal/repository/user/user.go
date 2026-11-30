// Package user 用户（nging_user）仓储。
//
// 密码算法使用 internal/auth（bcrypt，盐内嵌于哈希串，不再使用 Salt 列）。
package user

import (
	"cnb.cool/liumou178/GoPanel/internal/auth"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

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

// CreateFounder 创建创始人账号（安装向导）：bcrypt 哈希落库。
func (r *Repo) CreateFounder(username, password string) error {
	dbx, err := store.GetDB()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u := &ngingdata.User{
		Username: username,
		Password: hash,
		Disabled: `N`,
		Online:   `N`,
		Gender:   `secret`,
	}
	if err = dbx.Create(u).Error; err != nil {
		return err
	}
	// 正式 RBAC：首个账号自动绑定内置 admin 角色。没有角色绑定的账号
	// 在 Authz 下会被拒绝访问，不能依赖「登录成功即全权限」的旧语义。
	return rbacrepo.New().AssignAdminByUserID(u.Id)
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

// UpdatePassword 更新用户密码：重算 bcrypt 哈希落库（旧哈希立即失效，Salt 列不再使用）。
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
		`password`: hash,
	}).Error; err != nil {
		return err
	}
	// 同步内存副本，便于调用方后续继续使用
	u.Password = hash
	return nil
}
