// caddy_migrate.go caddy 主配置内嵌站点的拆分迁移（原子：备份 + 检查 + 回滚 + 重载）。
//
// 扫描纳管要求站点能按「配置文件」粒度管理，而用户既有的 caddy 站点常内嵌在
// 主 Caddyfile 里。本文件提供把内嵌站点块拆分为片段文件（import *.caddyfile
// 通配引入）的原子操作：任一步失败整体回滚（恢复主配置、删除新片段）。
package webserver

import (
	"fmt"
	"os"
	"path/filepath"
)

// CaddyMainName caddy 主配置文件名（ConfDir 下）
const CaddyMainName = `Caddyfile`

// caddyBackupSuffix 主配置迁移前的备份后缀（ConfDir 下）
const caddyBackupSuffix = `.bak-sitesync`

// MigrateCaddyEmbedded 把主 Caddyfile 中内嵌的站点块拆分为片段文件：
// 写入 newMain（移除内嵌块后的主配置）与 fragments（文件名 → 内容），
// 确保主配置含 import 通配行，检查失败整体回滚，成功后重载。
// 返回迁移写入的片段数。
func MigrateCaddyEmbedded(target *Target, newMain string, fragments map[string]string) (int, error) {
	mainFile := filepath.Join(target.ConfDir, CaddyMainName)
	// #nosec G304 -- 路径为托管 Caddy 配置目录内的固定主配置名
	backup, err := os.ReadFile(mainFile)
	if err != nil {
		return 0, fmt.Errorf(`读取主 Caddyfile 失败: %w`, err)
	}
	// #nosec G703 -- 路径为托管 Caddy 配置目录内的固定主配置名
	restore := func() {
		_ = os.WriteFile(mainFile, backup, 0o600)
		for name := range fragments {
			_ = os.Remove(filepath.Join(target.ConfDir, name))
		}
	}
	if err := os.MkdirAll(target.ConfDir, 0o750); err != nil {
		return 0, fmt.Errorf(`创建配置目录失败: %w`, err)
	}
	for name, content := range fragments {
		if err := os.WriteFile(filepath.Join(target.ConfDir, name), []byte(content), 0o600); err != nil {
			restore()
			return 0, fmt.Errorf(`写出站点片段 %s 失败: %w`, name, err)
		}
	}
	if err := os.WriteFile(mainFile, []byte(newMain), 0o600); err != nil {
		restore()
		return 0, fmt.Errorf(`写回主 Caddyfile 失败: %w`, err)
	}
	// 主配置缺失 import 通配行时补上（幂等），保证片段被引入
	if err := ensureCaddyImport(target); err != nil {
		restore()
		return 0, err
	}
	if err := checkTarget(target); err != nil {
		restore()
		return 0, fmt.Errorf(`配置检查未通过，已回滚: %w`, err)
	}
	if err := reloadTarget(target); err != nil {
		return 0, err
	}
	// #nosec G703 -- 备份名派生自托管 Caddy 主配置路径（仅追加固定后缀）
	// 全部成功后落备份（迁移前原文），供人工比对 / 回退
	_ = os.WriteFile(mainFile+caddyBackupSuffix, backup, 0o600)
	return len(fragments), nil
}

// RemoveCaddyBackup 清理迁移备份文件（确认无碍后调用）。
func RemoveCaddyBackup(target *Target) {
	_ = os.Remove(filepath.Join(target.ConfDir, CaddyMainName) + caddyBackupSuffix)
}
