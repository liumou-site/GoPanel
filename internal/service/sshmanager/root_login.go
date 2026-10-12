package sshmanager

// root_login.go root 登录权限的读取与设置。
// 从 service.go 抽离以控制单文件行数。

import (
	"fmt"
	"strings"

	sshdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/ssh"
)

// GetRootLogin 读取 root 登录权限
func (s *Service) GetRootLogin() (*sshdata.RootLoginInfo, error) {
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return nil, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
	}
	info := &sshdata.RootLoginInfo{
		Default: sshdata.RootLoginProhibitPassword,
		Config:  path,
		Options: []sshdata.RootLoginOption{
			{Value: string(sshdata.RootLoginNo), Label: sshdata.RootLoginNo.Label()},
			{Value: string(sshdata.RootLoginProhibitPassword), Label: sshdata.RootLoginProhibitPassword.Label()},
			{Value: string(sshdata.RootLoginYes), Label: sshdata.RootLoginYes.Label()},
		},
	}
	value := sshdata.RootLogin(strings.ToLower(cfg.get(`PermitRootLogin`)))
	if d := cfg.find(`PermitRootLogin`); d != nil {
		info.Explicit = true
	}
	// 兼容 without-password（旧版 OpenSSH 对 prohibit-password 的写法）
	if value == `without-password` || value == `forced-commands-only` {
		value = sshdata.RootLoginProhibitPassword
	}
	if !value.Valid() {
		value = info.Default
		info.Explicit = false
	}
	info.Value = value
	info.Label = value.Label()
	info.Password = parseYesNo(cfg.get(`PasswordAuthentication`), true)
	info.PublicKey = parseYesNo(cfg.get(`PubkeyAuthentication`), true)
	return info, nil
}

// SetRootLogin 设置 root 登录权限（返回备份文件路径）
func (s *Service) SetRootLogin(value sshdata.RootLogin) (string, error) {
	if !value.Valid() {
		return ``, fmt.Errorf(`%w: 不支持的档位 %q`, ErrInvalidInput, value)
	}
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return ``, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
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
