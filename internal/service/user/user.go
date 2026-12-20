// Package user 当前登录用户业务编排（不含 HTTP 语义）。
//
// 为什么单独建这一层（ISSUE #213）：原 handler/user 直接持有 repository/user
// 并调用 GetByUsername / CheckPassword / UpdatePassword，是全仓唯一处
// 「handler 跨层直调 repository」的架构违规。这里补齐 service 层，
// handler 只依赖本服务；登录（service/auth）与安装（service/setup）仍按既有
// 契约复用同一个 user.Repo 单例，本包不改动它们。
package user

import (
	"errors"
	"strings"
	"unicode"

	userdata "cnb.cool/liumou178/GoPanel/internal/model/user"

	rbacrepo "cnb.cool/liumou178/GoPanel/internal/repository/rbac"
	"cnb.cool/liumou178/GoPanel/internal/repository/user"
)

// 业务错误哨兵
var (
	// ErrNotFound 用户不存在
	ErrNotFound = errors.New(`用户不存在`)
	// ErrInvalidPassword 原密码错误
	ErrInvalidPassword = errors.New(`原密码错误`)
	// ErrPasswordTooShort 新密码过短
	ErrPasswordTooShort = errors.New(`新密码长度不能少于 8 位`)
	// ErrPasswordSame 新旧密码相同
	ErrPasswordSame = errors.New(`新密码不能与原密码相同`)
)

// minPasswordLen 新密码最小长度
const minPasswordLen = 8

// validatePasswordStrength 新密码至少 8 位，且包含字母、数字、符号中的至少两类。
func validatePasswordStrength(password string) bool {
	if len(password) < minPasswordLen {
		return false
	}
	var hasLetter, hasDigit, hasSymbol bool
	for _, r := range password {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
			hasDigit = true
		default:
			hasSymbol = true
		}
	}
	count := 0
	for _, ok := range []bool{hasLetter, hasDigit, hasSymbol} {
		if ok {
			count++
		}
	}
	return count >= 2
}

// Service 用户业务服务。
type Service struct {
	repo *user.Repo // 用户仓储
}

// New 创建用户服务。
func New(repo *user.Repo) *Service {
	return &Service{repo: repo}
}

// Repo 返回底层仓储（供 auth / setup 等在装配层复用同一实例）。
func (s *Service) Repo() *user.Repo { return s.repo }

// Info 查询当前登录用户信息。
func (s *Service) Info(username string) (*userdata.InfoResponse, error) {
	u, err := s.repo.GetByUsername(username)
	if err != nil {
		return nil, ErrNotFound
	}
	// 角色来自正式 RBAC 绑定，不再返回固定的 all。查询失败时返回空集合，
	// 由 Authz 继续按 fail-closed 判定；不能把查询异常伪装成「全权限」。
	roles, _ := rbacrepo.New().RoleNamesForUser(u.Username)
	if roles == nil {
		roles = []string{}
	}
	return &userdata.InfoResponse{
		ID:       u.Id,
		Username: u.Username,
		Name:     u.Username,
		Mobile:   u.Mobile,
		Roles:    roles,
	}, nil
}

// ChangePassword 校验原密码后更新为新密码（重算 bcrypt 哈希落库）。
// 调用方负责把 SM2 密文解密为明文后再传入。
func (s *Service) ChangePassword(username, oldPass, newPass string) error {
	if !validatePasswordStrength(newPass) {
		return ErrPasswordTooShort
	}
	if strings.Compare(newPass, oldPass) == 0 {
		return ErrPasswordSame
	}
	u, err := s.repo.GetByUsername(username)
	if err != nil {
		return ErrNotFound
	}
	if !s.repo.CheckPassword(u, oldPass) {
		return ErrInvalidPassword
	}
	return s.repo.UpdatePassword(u, newPass)
}
