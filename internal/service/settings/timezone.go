// timezone.go 时区查询与修改。
//
// 优先 timedatectl（systemd）；不可用时回退「重定向 /etc/localtime 软链」。
// 时区名必须是 IANA 名称（如 Asia/Shanghai），且在 /usr/share/zoneinfo 中
// 真实存在 —— 防止写进一个不存在的时区让系统时间显示错乱。
package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	settingsdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/settings"
)

// 系统路径（变量以便测试注入）
var (
	zoneinfoDir      = `/usr/share/zoneinfo`
	etcLocaltimePath = `/etc/localtime`
)

// timezonePattern 合法时区名：区域/城市 形态（禁止 ..，防路径穿越）
var timezonePattern = regexp.MustCompile(`^[A-Za-z0-9_+\-]+(/[A-Za-z0-9_+\-]+)*$`)

// TimezoneGet 组装时区视图（当前时区与 /etc/localtime 一致性）。
func TimezoneGet() *settingsdata.TimezoneInfo {
	tz := currentTimezone()
	return &settingsdata.TimezoneInfo{
		Current: tz,
		Applied: tz != `` && localtimeMatches(tz),
	}
}

// TimezoneSet 修改时区：优先 timedatectl set-timezone，回退重定向 /etc/localtime。
func TimezoneSet(tz string) (*settingsdata.TimezoneInfo, error) {
	tz = strings.TrimSpace(tz)
	if err := ValidateTimezone(tz); err != nil {
		return nil, err
	}
	if sysLookPath(`timedatectl`) != `` {
		if _, err := sysRun(`timedatectl`, `set-timezone`, tz); err != nil {
			return nil, fmt.Errorf(`timedatectl 设置时区失败：%v`, err)
		}
		return TimezoneGet(), nil
	}
	zoneFile := filepath.Join(zoneinfoDir, filepath.FromSlash(tz))
	// 先移除旧链接/文件再重建（ln -sf 对已存在目标的行为不可控，直接用系统调用）
	if err := os.Remove(etcLocaltimePath); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf(`移除旧 /etc/localtime 失败：%v`, err)
	}
	if err := os.Symlink(zoneFile, etcLocaltimePath); err != nil {
		return nil, fmt.Errorf(`重建 /etc/localtime 失败：%v`, err)
	}
	return TimezoneGet(), nil
}

// ValidateTimezone 校验时区：格式合法且在 zoneinfo 中真实存在（且不是目录）。
func ValidateTimezone(tz string) error {
	tz = strings.TrimSpace(tz)
	if tz == `` {
		return fmt.Errorf(`时区不能为空`)
	}
	if strings.Contains(tz, `..`) || !timezonePattern.MatchString(tz) {
		return fmt.Errorf(`时区名不合法：%s（请使用 IANA 名称，如 Asia/Shanghai）`, tz)
	}
	zoneFile := filepath.Join(zoneinfoDir, filepath.FromSlash(tz))
	info, err := os.Stat(zoneFile)
	if err != nil {
		return fmt.Errorf(`时区不存在：%s（请使用 IANA 名称，如 Asia/Shanghai）`, tz)
	}
	if info.IsDir() {
		return fmt.Errorf(`%s 是时区分组目录而非具体时区（请填写如 Asia/Shanghai）`, tz)
	}
	return nil
}

// currentTimezone 当前时区：优先 timedatectl，回退解析 /etc/localtime 软链。
func currentTimezone() string {
	if sysLookPath(`timedatectl`) != `` {
		if out, err := sysRun(`timedatectl`, `show`, `-p`, `Timezone`, `--value`); err == nil {
			if tz := strings.TrimSpace(out); tz != `` {
				return tz
			}
		}
	}
	if target, err := os.Readlink(etcLocaltimePath); err == nil {
		return timezoneFromPath(target)
	}
	return ``
}

// timezoneFromPath 从 /etc/localtime 目标路径反推 IANA 时区名。
func timezoneFromPath(target string) string {
	clean := filepath.ToSlash(filepath.Clean(target))
	if idx := strings.Index(clean, `zoneinfo/`); idx >= 0 {
		return clean[idx+len(`zoneinfo/`):]
	}
	return ``
}

// localtimeMatches /etc/localtime 解析后是否指向目标时区。
func localtimeMatches(tz string) bool {
	target, err := os.Readlink(etcLocaltimePath)
	if err != nil {
		return false
	}
	return timezoneFromPath(target) == tz
}
