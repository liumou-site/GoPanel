// setup_config.go 面板配置文件 [desktop] 段的合并写入与热应用。
//
// 策略是「文本级段合并」而非整树重编码：config.toml 含数据库凭据与人工注释，
// 整树 toml.Marshal 会丢注释与键序。这里只定位 [desktop] 段、就地更新调用方
// 指定的键（未涉及的键原样保留）；写前自动备份，写时临时文件 + rename 原子替换。
package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/config"
)

// sectionRe 匹配 [desktop] 段头（严格小写，避免误伤其它段）。
var sectionRe = regexp.MustCompile(`^\[desktop\]\s*$`)

// desktopKeyOrder 受管键的写入顺序（缺失时按此顺序补齐，便于阅读）。
var desktopKeyOrder = []string{
	`enabled`,
	`display`,
	`vnc_addr`,
	`auto_start_vnc`,
	`guacd_addr`,
	`vnc_addr_for_guacd`,
	`vnc_password`,
}

// defaultDesktopValues 一键配置使用的默认值：只补缺失键，不覆盖用户已有取值
// （例如用户把采集端口改成了 5901，再次快捷配置不能把它重置回 5900）。
var defaultDesktopValues = map[string]string{
	`enabled`:        `true`,
	`display`:        `:0`,
	`vnc_addr`:       `127.0.0.1:5900`,
	`auto_start_vnc`: `true`,
	`guacd_addr`:     `127.0.0.1:4822`,
}

// mergeDesktopConfig 合并写入 [desktop] 段（备份 + 原子替换）。
// preserveExisting=true 时只补缺失键；false 时用 values 覆盖同键。
func mergeDesktopConfig(path string, values map[string]string, preserveExisting bool) error {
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
	out := make([]string, 0, len(lines)+len(values))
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
			out = appendMissingKeys(out, seen, values)
			inSection = false
			out = append(out, line)
			continue
		}
		if k, ok := managedKeyInLine(trimmed, values); ok {
			seen[k] = true
			if preserveExisting {
				out = append(out, line)
			} else {
				out = append(out, fmt.Sprintf(`%s = %s`, k, formatDesktopValue(k, values[k])))
			}
			continue
		}
		out = append(out, line)
	}
	if inSection {
		out = appendMissingKeys(out, seen, values)
	} else {
		// 不存在 [desktop] 段：末尾追加
		if n := len(out); n > 0 && strings.Compare(strings.TrimSpace(out[n-1]), ``) != 0 {
			out = append(out, ``)
		}
		out = append(out, `[desktop]`)
		for _, k := range desktopKeyOrder {
			if _, ok := values[k]; ok {
				out = append(out, fmt.Sprintf(`%s = %s`, k, formatDesktopValue(k, values[k])))
			}
		}
	}
	return writeConfigAtomic(path, strings.Join(out, "\n"), info.Mode().Perm())
}

// managedKeyInLine 解析段内 `key = value` 行，若是本次要写的键则返回小写键名。
func managedKeyInLine(line string, values map[string]string) (string, bool) {
	if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
		return ``, false
	}
	eq := strings.Index(line, `=`)
	if eq < 0 {
		return ``, false
	}
	key := strings.ToLower(strings.TrimSpace(line[:eq]))
	if _, ok := values[key]; ok {
		return key, true
	}
	return ``, false
}

// appendMissingKeys 把尚未出现的键补到段尾（按固定顺序）。
func appendMissingKeys(out []string, seen map[string]bool, values map[string]string) []string {
	for _, k := range desktopKeyOrder {
		v, ok := values[k]
		if !ok || seen[k] {
			continue
		}
		out = append(out, fmt.Sprintf(`%s = %s`, k, formatDesktopValue(k, v)))
		seen[k] = true
	}
	return out
}

// formatDesktopValue 按 TOML 语法格式化取值：布尔裸写，其余加引号。
func formatDesktopValue(key, value string) string {
	switch key {
	case `enabled`, `auto_start_vnc`:
		return value
	default:
		return strconv.Quote(value)
	}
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
	if strings.Compare(path, ``) == 0 {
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
