// setup_config.go 面板配置文件 [desktop] 段的合并写入与热应用。
//
// 策略是「文本级段合并」而非整树重编码：config.toml 含数据库凭据与人工注释，
// 整树 toml.Marshal 会丢注释与键序。这里只定位 [desktop] 段、就地更新我们管理的
// 几个键（保留 vnc_password / vnc_addr_for_guacd 等未涉及键），缺失则追加；
// 写前自动备份，写时临时文件 + rename 原子替换，权限沿用原文件。
package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// sectionRe 匹配 [desktop] 段头（严格小写，避免误伤其它段）。
var sectionRe = regexp.MustCompile(`^\[desktop\]\s*$`)

// managedDesktopKeys 一键配置写入 [desktop] 段的键（顺序固定，便于阅读）。
var managedDesktopKeys = []string{
	`enabled`,
	`display`,
	`vnc_addr`,
	`auto_start_vnc`,
	`guacd_addr`,
}

// managedDesktopValues 我们写入的固定取值（与首屏默认口径一致）。
var managedDesktopValues = map[string]string{
	`enabled`:        `true`,
	`display`:        `":0"`,
	`vnc_addr`:       `"127.0.0.1:5900"`,
	`auto_start_vnc`: `true`,
	`guacd_addr`:     `"127.0.0.1:4822"`,
}

// mergeDesktopConfig 合并写入 [desktop] 段（备份 + 原子替换）。
func mergeDesktopConfig(path string) error {
	raw, err := os.ReadFile(path) // #nosec G304 -- path 为面板自身 config.toml 路径（config 包解析得出，非 HTTP 输入）
	if err != nil {
		return err
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		return statErr
	}
	if err := backupConfigFile(path, info.Mode().Perm()); err != nil {
		return err
	}

	lines := strings.Split(string(raw), "\n")
	out := make([]string, 0, len(lines)+len(managedDesktopKeys))
	inSection := false
	seen := map[string]bool{}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inSection {
			out = append(out, line)
			if sectionRe.MatchString(trimmed) {
				inSection = true
			}
			continue
		}
		// 已在 [desktop] 段内
		if strings.HasPrefix(trimmed, `[`) {
			// 新段开始：先补完缺失键，再输出该段头
			out = appendMissingKeys(out, seen)
			inSection = false
			out = append(out, line)
			continue
		}
		if k, ok := managedKeyInLine(trimmed); ok {
			seen[k] = true
			out = append(out, fmt.Sprintf(`%s = %s`, k, managedDesktopValues[k]))
			continue
		}
		out = append(out, line)
	}
	if inSection {
		out = appendMissingKeys(out, seen)
	} else {
		// 不存在 [desktop] 段：末尾追加
		if n := len(out); n > 0 && strings.TrimSpace(out[n-1]) != `` {
			out = append(out, ``)
		}
		out = append(out, `[desktop]`)
		for _, k := range managedDesktopKeys {
			out = append(out, fmt.Sprintf(`%s = %s`, k, managedDesktopValues[k]))
		}
	}
	return writeConfigAtomic(path, strings.Join(out, "\n"), info.Mode().Perm())
}

// managedKeyInLine 解析段内 `key = value` 行，若是受管键则返回小写键名。
func managedKeyInLine(line string) (string, bool) {
	if line == `` || strings.HasPrefix(line, `#`) {
		return ``, false
	}
	eq := strings.Index(line, `=`)
	if eq < 0 {
		return ``, false
	}
	key := strings.ToLower(strings.TrimSpace(line[:eq]))
	if _, ok := managedDesktopValues[key]; ok {
		return key, true
	}
	return ``, false
}

// appendMissingKeys 把尚未出现的受管键补到段尾（保持顺序）。
func appendMissingKeys(out []string, seen map[string]bool) []string {
	for _, k := range managedDesktopKeys {
		if !seen[k] {
			out = append(out, fmt.Sprintf(`%s = %s`, k, managedDesktopValues[k]))
			seen[k] = true
		}
	}
	return out
}

// backupConfigFile 备份原文件（权限沿用），失败即中止写入。
func backupConfigFile(path string, mode os.FileMode) error {
	src, err := os.ReadFile(path) // #nosec G304 -- path 为面板自身 config.toml 备份路径，非 HTTP 输入
	if err != nil {
		return err
	}
	backup := fmt.Sprintf(`%s.gopanel-bak-%d`, path, os.Getpid())
	return os.WriteFile(backup, src, mode) // #nosec G703 -- 备份名派生自面板 config.toml 路径，仅追加固定后缀与 pid
}

// writeConfigAtomic 临时文件写完后 rename 原子替换（同目录保证同文件系统）。
func writeConfigAtomic(path, content string, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, `.gopanel-desktop-*.tmp`)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// applyDesktopConfig 重新加载配置文件并热注入运行参数，规避「改完必须重启面板」。
func applyDesktopConfig() {
	path := currentConfigFile()
	if path == `` {
		return
	}
	cfg, err := config.Load(path)
	if err != nil {
		return
	}
	Configure(Options{
		Enabled:         cfg.Desktop.Enabled,
		Display:         cfg.Desktop.Display,
		VNCAddr:         cfg.Desktop.VNCAddr,
		VNCPassword:     cfg.Desktop.VNCPassword,
		AutoStartVNC:    cfg.Desktop.AutoStartVNC,
		GuacdAddr:       cfg.Desktop.GuacdAddr,
		VNCAddrForGuacd: cfg.Desktop.VNCAddrForGuacd,
		ConfigFile:      path,
	})
}
