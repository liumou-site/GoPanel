// Package setup 安装向导业务编排（不含 HTTP 语义）。
//
// 数据库连接与表迁移在启动阶段完成（TOML/env 必配），
// 安装向导只负责：查询安装状态 → 校验管理员账号 → 创建创始人。
// 安装状态判定以数据库为准（存在任意用户即视为已安装）。
package setup

import (
	"errors"
	"regexp"
	"strings"
	"unicode"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/user"
)

// 校验常量（与旧安装向导保持一致）。
const (
	UsernameMinLen = 1
	UsernameMaxLen = 32
	PasswordMinLen = 8
	PasswordMaxLen = 64
)

// usernamePattern 用户名允许字符：字母、数字、下划线、短横线、点与 @。
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.@-]+$`)

// ErrUsernameTaken 用户名已存在。
var ErrUsernameTaken = errors.New("用户名已经存在")

// Service 安装向导服务。
type Service struct {
	users *user.Repo // 用户仓储（校验用户名、创建创始人）
}

// New 创建安装向导服务。
func New(users *user.Repo) *Service {
	return &Service{users: users}
}

// ValidateUsername 校验管理员用户名（宽松策略，安全边界由密码承担）。
func (s *Service) ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if len(username) == 0 {
		return errors.New("用户名不能为空")
	}
	if len(username) > UsernameMaxLen {
		return errors.New("用户名不能超过32个字符")
	}
	for _, r := range username {
		if unicode.IsSpace(r) {
			return errors.New("用户名不能包含空格")
		}
	}
	if !usernamePattern.MatchString(username) {
		return errors.New("用户名只能由字母、数字、下划线、短横线、点或@组成")
	}
	return nil
}

// ValidatePassword 校验管理员密码（8-64 位，至少包含字母/数字/符号两类）。
func (s *Service) ValidatePassword(password string) error {
	if len(password) == 0 {
		return errors.New("密码不能为空")
	}
	if len(password) < PasswordMinLen {
		return errors.New("密码不能少于8个字符")
	}
	if len(password) > PasswordMaxLen {
		return errors.New("密码不能超过64个字符")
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
	categories := 0
	for _, ok := range []bool{hasLetter, hasDigit, hasSymbol} {
		if ok {
			categories++
		}
	}
	if categories < 2 {
		return errors.New("密码需包含字母、数字、符号中的至少两类")
	}
	return nil
}

// Installed 返回系统是否已安装（存在任意用户即视为已安装）。
func (s *Service) Installed() (bool, error) {
	return s.users.AnyExists()
}

// Install 校验并创建创始人账号（幂等保护：已安装时拒绝）。
func (s *Service) Install(username, password string) error {
	username = strings.TrimSpace(username)
	if err := s.ValidateUsername(username); err != nil {
		return err
	}
	if err := s.ValidatePassword(password); err != nil {
		return err
	}
	exists, err := s.users.FounderExists(username)
	if err != nil {
		return err
	}
	if exists {
		return ErrUsernameTaken
	}
	return s.users.CreateFounder(username, password)
}
