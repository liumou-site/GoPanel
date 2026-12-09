// hostname.go 主机名查询与修改。
//
// 优先 hostnamectl（systemd）；不可用时回退「写 /etc/hostname + hostname 命令」。
// /etc/hosts 中 127.0.1.1 段的旧静态名同步替换（先备份），避免 Debian 系按
// 主机名解析（sudo 等）因旧名失效而报错。
package settings

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// hostnameLabelPattern 单个主机名 label：字母数字与连字符，不以连字符开头或结尾
var hostnameLabelPattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)

// 系统文件路径（变量以便测试注入）
var (
	etcHostnamePath = `/etc/hostname`
	etcHostsPath    = `/etc/hosts`
)

// HostnameGet 组装主机名视图（静态名 / 内核瞬态名 / pretty 名 / 一致性）。
func HostnameGet() *settingsdata.HostnameInfo {
	staticName := readStaticHostname()
	transient, _ := os.Hostname()
	info := &settingsdata.HostnameInfo{
		Static:    staticName,
		Transient: transient,
		Pretty:    hostnamePretty(),
		Applied:   strings.Compare(staticName, ``) != 0 && strings.EqualFold(staticName, transient),
		Warnings:  []string{},
	}
	return info
}

// HostnameSet 修改主机名：优先 hostnamectl，回退 /etc/hostname + hostname 命令。
func HostnameSet(name string) (*settingsdata.HostnameInfo, error) {
	name = strings.TrimSuffix(strings.TrimSpace(name), `.`)
	if err := ValidateHostname(name); err != nil {
		return nil, err
	}
	old := readStaticHostname()
	warnings := []string{}
	applied := false
	if strings.Compare(sysLookPath(`hostnamectl`), ``) != 0 {
		if _, err := sysRun(`hostnamectl`, `set-hostname`, name); err == nil {
			applied = true
		}
	}
	if !applied {
		if err := os.WriteFile(etcHostnamePath, []byte(name+"\n"), 0o644); err != nil { // #nosec G306 -- /etc/hostname 按发行版惯例 0644
			return nil, fmt.Errorf(`写入 %s 失败：%v`, etcHostnamePath, err)
		}
		if _, err := sysRun(`hostname`, name); err != nil {
			warnings = append(warnings, `静态主机名已写入，但设置内核瞬态主机名失败（重启后生效）：`+err.Error())
		}
	}
	if strings.Compare(old, ``) != 0 && !strings.EqualFold(old, name) {
		if msg, changed := updateEtcHosts(old, name); changed {
			warnings = append(warnings, msg)
		}
	}
	info := HostnameGet()
	info.Warnings = warnings
	return info, nil
}

// ValidateHostname 校验主机名：单个 label（≤63）或 FQDN（总长 ≤253）。
func ValidateHostname(name string) error {
	name = strings.TrimSuffix(strings.TrimSpace(name), `.`)
	if strings.Compare(name, ``) == 0 {
		return fmt.Errorf(`主机名不能为空`)
	}
	if len(name) > 253 {
		return fmt.Errorf(`主机名过长（最多 253 字符）`)
	}
	for _, label := range strings.Split(name, `.`) {
		if len(label) == 0 || len(label) > 63 || !hostnameLabelPattern.MatchString(label) {
			return fmt.Errorf(`主机名不合法：%s（每段 1-63 位，仅限字母、数字与连字符，且不以连字符开头或结尾）`, name)
		}
	}
	return nil
}

// readStaticHostname 读 /etc/hostname（缺失 / 不可读返回空）。
func readStaticHostname() string {
	data, err := os.ReadFile(etcHostnamePath) // #nosec G304 -- 固定系统路径
	if err != nil {
		return ``
	}
	return strings.TrimSpace(string(data))
}

// hostnamePretty 取 pretty 主机名（hostnamectl 不可用返回空）。
func hostnamePretty() string {
	if strings.Compare(sysLookPath(`hostnamectl`), ``) == 0 {
		return ``
	}
	out, err := sysRun(`hostnamectl`, `--pretty`)
	if err != nil {
		return ``
	}
	return strings.TrimSpace(out)
}

// updateEtcHosts 把 /etc/hosts 中 127.0.1.1 段的旧静态主机名替换为新名。
// 仅当存在该形态映射时才改写（先备份原文件），返回提示与是否发生变更。
func updateEtcHosts(old, current string) (string, bool) {
	data, err := os.ReadFile(etcHostsPath) // #nosec G304 -- 固定系统路径
	if err != nil {
		return ``, false
	}
	lines := strings.Split(string(data), "\n")
	changed := false
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.Compare(fields[0], `127.0.1.1`) == 0 && slices.Contains(fields[1:], old) {
			lines[i] = strings.Replace(line, old, current, 1)
			changed = true
		}
	}
	if !changed {
		return ``, false
	}
	backup := etcHostsPath + `.gopanel.bak`
	if err := os.WriteFile(backup, data, 0o644); err != nil { // #nosec G306,G703 -- /etc/hosts 备份保持 0644，路径为常量
		return fmt.Sprintf(`已跳过 /etc/hosts 更新：备份写入 %s 失败：%v`, backup, err), false
	}
	if err := os.WriteFile(etcHostsPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil { // #nosec G306,G703 -- /etc/hosts 按发行版惯例 0644，路径为常量
		return fmt.Sprintf(`已跳过 /etc/hosts 更新：写入失败：%v`, err), false
	}
	return fmt.Sprintf(`/etc/hosts 中 127.0.1.1 的旧主机名 %s 已替换为 %s（备份：%s）`, old, current, backup), true
}
