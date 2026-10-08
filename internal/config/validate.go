// validate.go 配置校验与默认值补齐。
//
// 职责：类型归一化 → 连接字段兜底 → 端口兜底 → 访问管控条目校验。
// 不读环境变量（环境变量接线见 bindings.go）。
package config

import (
	"fmt"
	"net"
	"path/filepath"
	"strings"
)

// Validate 校验关键配置项并补齐可推断的默认值。
//
// 数据库类型不再要求必填：空值按 DefaultDBType（sqlite）处理，
// 既能被环境变量 DB_TYPE / GOPANEL_DB_TYPE 驱动，也支持无配置文件启动。
func (c *Config) Validate() error {
	normalized, err := NormalizeDBType(c.DB.Type)
	if err != nil {
		return err
	}
	c.DB.Type = normalized
	c.DB.normalize()

	if c.Server.Port == 0 {
		c.Server.Port = DefaultPort
	}
	if c.DB.DatabaseFile != "" && c.DB.Database == "" {
		c.DB.Database = c.DB.DatabaseFile
	}
	if err := validateTerminalAllowIPs(c.Terminal.AllowIPs); err != nil {
		return err
	}
	return validatePathGuardDirs(&c.PathGuard)
}

// validatePathGuardDirs 校验路径围栏追加白名单：必须是绝对路径，且不允许
// 等于文件系统根 —— 追加一项 "/" 等于把整个围栏作废，属于明显误配，直接拒绝
// 启动（与终端白名单同口径 fail-fast）。
func validatePathGuardDirs(pg *PathGuard) error {
	dirs := make([]string, 0, len(pg.Dirs))
	seen := make(map[string]bool, len(pg.Dirs))
	for _, item := range pg.Dirs {
		entry := strings.TrimSpace(item)
		if entry == "" {
			return fmt.Errorf("pathguard.dirs 存在空条目，请删除多余逗号或补全目录")
		}
		if !filepath.IsAbs(entry) {
			return fmt.Errorf("pathguard.dirs 条目 %q 不是绝对路径", item)
		}
		clean := filepath.Clean(entry)
		if clean == string(filepath.Separator) {
			return fmt.Errorf("pathguard.dirs 不允许配置为 %q（等于放开整个文件系统）", clean)
		}
		if seen[clean] {
			continue
		}
		seen[clean] = true
		dirs = append(dirs, clean)
	}
	pg.Dirs = dirs
	return nil
}

// validateTerminalAllowIPs 校验宿主机终端白名单条目（单 IP 或 CIDR 网段）。
//
// 白名单只能经 shell 修改配置文件后重启生效，条目非法时直接拒绝启动
// （fail-fast）：带病运行会把「写错一条网段」放大成「整份白名单失效」。
func validateTerminalAllowIPs(entries []string) error {
	for _, item := range entries {
		entry := strings.TrimSpace(item)
		if entry == "" {
			return fmt.Errorf("terminal.allow_ips 存在空条目，请删除多余逗号或补全 IP / 网段")
		}
		if strings.Contains(entry, "/") {
			if _, _, err := net.ParseCIDR(entry); err != nil {
				return fmt.Errorf("terminal.allow_ips 条目 %q 不是合法网段（CIDR 写法，如 10.0.0.0/8）", item)
			}
			continue
		}
		if net.ParseIP(entry) == nil {
			return fmt.Errorf("terminal.allow_ips 条目 %q 不是合法 IP 或网段（CIDR）", item)
		}
	}
	return nil
}
