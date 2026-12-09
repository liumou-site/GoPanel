package sshmanager

// whitelist.go SSH 登录白名单（AllowUsers / DenyUsers）。
// 从 service.go 抽离以控制单文件行数。

import (
	"fmt"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// GetWhitelist 读取登录白名单（AllowUsers / DenyUsers）
func (s *Service) GetWhitelist() (*sshdata.Whitelist, error) {
	path := s.ConfigPath()
	cfg, err := loadSSHDConfig(s.resolve(path))
	if err != nil {
		return nil, fmt.Errorf(`%w: 读取 %s 失败`, ErrNotAvailable, path)
	}
	wl := &sshdata.Whitelist{Mode: sshdata.WhitelistModeOff, Entries: []*sshdata.WhitelistEntry{}, System: s.systemUsers()}
	for _, keyword := range []string{`AllowUsers`, `DenyUsers`} {
		entries := parseUserDirective(cfg, keyword)
		if len(entries) == 0 {
			continue
		}
		if strings.EqualFold(keyword, `AllowUsers`) {
			wl.Mode = sshdata.WhitelistModeAllow
		} else {
			wl.Mode = sshdata.WhitelistModeDeny
		}
		wl.Entries = entries
		wl.Enabled = true
		break // 两种指令同时存在时以 AllowUsers（更严格的语义）为准
	}
	return wl, nil
}

// parseUserDirective 解析 AllowUsers / DenyUsers 指令为条目列表
func parseUserDirective(cfg *sshdConfig, keyword string) []*sshdata.WhitelistEntry {
	var entries []*sshdata.WhitelistEntry
	seen := map[string]bool{}
	for _, d := range cfg.findAll(keyword) {
		for _, field := range splitFields(d.Value) {
			user, host, raw := splitUserAt(field)
			if strings.Compare(user, ``) == 0 || seen[raw] {
				continue
			}
			seen[raw] = true
			entries = append(entries, &sshdata.WhitelistEntry{User: user, From: host, Raw: raw})
		}
	}
	return entries
}

// SetWhitelist 设置登录白名单
// entries 中的 User 为系统账号，From 可选（限定来源主机）。
func (s *Service) SetWhitelist(mode sshdata.WhitelistMode, entries []*sshdata.WhitelistEntry) (string, error) {
	if !mode.Valid() {
		return ``, fmt.Errorf(`%w: 不支持的模式 %q`, ErrInvalidInput, mode)
	}
	cleaned := make([]*sshdata.WhitelistEntry, 0, len(entries))
	for _, e := range entries {
		if e == nil {
			continue
		}
		userName := strings.TrimSpace(e.User)
		if strings.Compare(userName, ``) == 0 {
			continue
		}
		if !validUserName(userName) {
			return ``, fmt.Errorf(`%w: 非法的用户名 %q`, ErrInvalidInput, userName)
		}
		from := strings.TrimSpace(e.From)
		if strings.Compare(from, ``) != 0 && !validFromPattern(from) {
			return ``, fmt.Errorf(`%w: 非法的来源 %q（支持 IP、CIDR、主机名与 * 通配）`, ErrInvalidInput, from)
		}
		cleaned = append(cleaned, &sshdata.WhitelistEntry{User: userName, From: from})
	}
	if strings.Compare(string(mode), string(sshdata.WhitelistModeOff)) != 0 && len(cleaned) == 0 {
		return ``, fmt.Errorf(`%w: 启用白名单时至少需要一条规则`, ErrInvalidInput)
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
	// 先清理两种指令，再按需写入，避免残留造成语义冲突
	cfg.remove(`AllowUsers`, `由 GoPanel 清理（重新设置登录白名单）`)
	cfg.remove(`DenyUsers`, `由 GoPanel 清理（重新设置登录白名单）`)
	switch mode {
	case sshdata.WhitelistModeAllow:
		cfg.set(`AllowUsers`, joinEntries(cleaned))
	case sshdata.WhitelistModeDeny:
		cfg.set(`DenyUsers`, joinEntries(cleaned))
	case sshdata.WhitelistModeOff:
		// 仅清理，不再写入
	}
	if err := cfg.save(); err != nil {
		return backup, err
	}
	return backup, nil
}

// joinEntries 把条目拼接为 sshd 指令值（user@host 形式）
func joinEntries(entries []*sshdata.WhitelistEntry) string {
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.Compare(e.From, ``) == 0 {
			parts = append(parts, e.User)
			continue
		}
		parts = append(parts, e.User+`@`+e.From)
	}
	return strings.Join(parts, ` `)
}

// validFromPattern 校验 user@host 中的 host 部分
func validFromPattern(from string) bool {
	if strings.Compare(from, `*`) == 0 {
		return true
	}
	if len(from) > 255 {
		return false
	}
	for _, r := range from {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '-', r == ':', r == '/', r == '*', r == '_':
		default:
			return false
		}
	}
	return true
}
