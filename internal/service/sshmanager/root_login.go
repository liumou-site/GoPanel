package sshmanager

// root_login.go 全局登录方式与 root 登录权限的读取与设置。
// 从 service.go 抽离以控制单文件行数。

import (
	"fmt"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// globalLoginOptions 全局登录方式的固定选项。
func globalLoginOptions() []sshdata.LoginModeOption {
	return []sshdata.LoginModeOption{
		{
			Value:       string(sshdata.LoginModePassword),
			Label:       sshdata.LoginModePassword.Label(),
			Description: `公钥与密码均可登录（全局未限制密码认证）`,
		},
		{
			Value:       string(sshdata.LoginModeKeyOnly),
			Label:       sshdata.LoginModeKeyOnly.Label(),
			Description: `关闭 PasswordAuthentication，仅允许公钥认证`,
		},
	}
}

// rootLoginOptions root 三档选项；仅密钥模式下禁用「允许密码登录」。
func rootLoginOptions(mode sshdata.LoginMode) []sshdata.RootLoginOption {
	options := []sshdata.RootLoginOption{
		{Value: string(sshdata.RootLoginNo), Label: sshdata.RootLoginNo.Label()},
		{Value: string(sshdata.RootLoginProhibitPassword), Label: sshdata.RootLoginProhibitPassword.Label()},
		{Value: string(sshdata.RootLoginYes), Label: sshdata.RootLoginYes.Label()},
	}
	for i := range options {
		if !mode.AllowsRoot(sshdata.RootLogin(options[i].Value)) {
			options[i].Disabled = true
			options[i].Reason = `全局登录方式为仅密钥登录，root 不能开启密码登录`
		}
	}
	return options
}

// readRootLogin 读取生效的 PermitRootLogin 档位（兼容 without-password 写法）。
func readRootLogin(cfg *sshdConfig) (value sshdata.RootLogin, explicit bool) {
	value = sshdata.RootLogin(strings.ToLower(cfg.get(`PermitRootLogin`)))
	if d := cfg.find(`PermitRootLogin`); d != nil {
		explicit = true
	}
	// 兼容 without-password（旧版 OpenSSH 对 prohibit-password 的写法）
	if strings.Compare(string(value), `without-password`) == 0 || strings.Compare(string(value), `forced-commands-only`) == 0 {
		value = sshdata.RootLoginProhibitPassword
	}
	if !value.Valid() {
		value = sshdata.RootLoginProhibitPassword
		explicit = false
	}
	return value, explicit
}

// readGlobalLoginMode 读取全局登录方式；未显式配置时 OpenSSH 默认允许密码认证。
func readGlobalLoginMode(cfg *sshdConfig) (mode sshdata.LoginMode, explicit bool) {
	mode = sshdata.LoginModePassword
	if d := cfg.find(`PasswordAuthentication`); d != nil {
		explicit = true
		if !parseYesNo(unquote(d.Value), true) {
			mode = sshdata.LoginModeKeyOnly
		}
	}
	return mode, explicit
}

// GetGlobalLogin 读取全局登录方式。
func (s *Service) GetGlobalLogin() (*sshdata.GlobalLoginInfo, error) {
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return nil, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
	}
	mode, explicit := readGlobalLoginMode(cfg)
	root, _ := readRootLogin(cfg)
	return &sshdata.GlobalLoginInfo{
		Mode:         mode,
		Label:        mode.Label(),
		Explicit:     explicit,
		Password:     mode.PasswordEnabled(),
		PublicKey:    parseYesNo(cfg.get(`PubkeyAuthentication`), true),
		Config:       path,
		Options:      globalLoginOptions(),
		Root:         root,
		RootLabel:    root.Label(),
		Inconsistent: !mode.AllowsRoot(root),
	}, nil
}

// GetRootLogin 读取 root 登录权限，并按全局登录方式限制可选项。
func (s *Service) GetRootLogin() (*sshdata.RootLoginInfo, error) {
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return nil, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
	}
	mode, globalExplicit := readGlobalLoginMode(cfg)
	value, explicit := readRootLogin(cfg)
	return &sshdata.RootLoginInfo{
		Value:          value,
		Label:          value.Label(),
		Explicit:       explicit,
		Default:        sshdata.RootLoginProhibitPassword,
		Password:       mode.PasswordEnabled(),
		Config:         path,
		Options:        rootLoginOptions(mode),
		PublicKey:      parseYesNo(cfg.get(`PubkeyAuthentication`), true),
		GlobalMode:     mode,
		GlobalLabel:    mode.Label(),
		GlobalExplicit: globalExplicit,
		Inconsistent:   !mode.AllowsRoot(value),
	}, nil
}

// SetRootLogin 设置 root 登录权限（返回备份文件路径）。
// 全局为仅密钥登录时拒绝 root=yes，保证 root 档位始终是全局方式的子集。
func (s *Service) SetRootLogin(value sshdata.RootLogin) (string, error) {
	if !value.Valid() {
		return ``, fmt.Errorf(`%w: 不支持的档位 %q`, ErrInvalidInput, value)
	}
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return ``, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
	}
	mode, _ := readGlobalLoginMode(cfg)
	if !mode.AllowsRoot(value) {
		return ``, ErrRootLoginNotAllowed
	}
	backup, err := cfg.backup()
	if err != nil {
		return ``, fmt.Errorf(`%w: 备份 %s 失败: %v`, ErrPermission, path, err)
	}
	cfg.set(`PermitRootLogin`, string(value))
	if err := cfg.save(); err != nil {
		return backup, err
	}
	return backup, nil
}

// SetGlobalLogin 设置全局登录方式。
// 切换到仅密钥登录时，若 root 当前允许密码登录，会同步降为 prohibit-password，
// 保证「root 登录档位是全局登录方式子集」的约束在写盘后立即成立。
func (s *Service) SetGlobalLogin(mode sshdata.LoginMode) (backup string, rootAdjusted bool, rootValue sshdata.RootLogin, err error) {
	if !mode.Valid() {
		return ``, false, ``, fmt.Errorf(`%w: 不支持的登录方式 %q`, ErrInvalidInput, mode)
	}
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return ``, false, ``, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
	}
	backup, err = cfg.backup()
	if err != nil {
		return ``, false, ``, fmt.Errorf(`%w: 备份 %s 失败: %v`, ErrPermission, path, err)
	}
	passwordValue := `yes`
	if strings.Compare(string(mode), string(sshdata.LoginModeKeyOnly)) == 0 {
		passwordValue = `no`
	}
	cfg.set(`PasswordAuthentication`, passwordValue)
	rootValue, _ = readRootLogin(cfg)
	if strings.Compare(string(mode), string(sshdata.LoginModeKeyOnly)) == 0 && strings.Compare(string(rootValue), string(sshdata.RootLoginYes)) == 0 {
		cfg.set(`PermitRootLogin`, string(sshdata.RootLoginProhibitPassword))
		rootValue = sshdata.RootLoginProhibitPassword
		rootAdjusted = true
	}
	if err := cfg.save(); err != nil {
		return backup, rootAdjusted, rootValue, err
	}
	return backup, rootAdjusted, rootValue, nil
}

// parseYesNo 解析 yes/no 配置值
func parseYesNo(v string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case `yes`:
		return true
	case `no`:
		return false
	}
	return def
}
