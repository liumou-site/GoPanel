// Package auth 登录/登出业务编排（不含 HTTP 语义）。
package auth

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/auth"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"

	"cnb.cool/liumou178/GoPanel/internal/repository/user"
)

// ErrUserNotFound 用户不存在或密码错误（不区分细节，防枚举）。
var ErrUserNotFound = errors.New("用户名或密码错误")

// ErrUserDisabled 账号被禁用。
var ErrUserDisabled = errors.New("账号已被禁用")

// LoginService 登录编排服务。
type LoginService struct {
	users *user.Repo // 用户仓储：按用户名查询、校验密码、判断是否禁用
}

// NewLogin 创建登录服务。
func NewLogin(users *user.Repo) *LoginService {
	return &LoginService{users: users}
}

// Login 校验用户名密码，成功返回用户信息。
// 密码错误与用户不存在统一返回 ErrUserNotFound。
func (s *LoginService) Login(username, password string) (*ngingdata.User, error) {
	u, err := s.users.GetByUsername(username)
	if err != nil {
		// 消耗与真实 bcrypt 校验相同的时间，避免通过响应耗时枚举用户名。
		auth.DummyCheckPassword(password)
		return nil, ErrUserNotFound
	}
	if strings.EqualFold(u.Disabled, `Y`) {
		return nil, ErrUserDisabled
	}
	if !s.users.CheckPassword(u, password) {
		return nil, ErrUserNotFound
	}
	return u, nil
}
