// hosts.go /etc/hosts 的读取、解析与保存。
//
// 行模型：解析记录（entry）结构化编辑，注释 / 空行 / 历史遗留行（raw）原样
// 保留，保存时按原顺序拼回——用户的自定义注释不丢。
// 写入策略与 dns_apply.go 同口径：先备份到 /etc/hosts.gopanel.bak，
// 再临时文件 + rename 原子写回（0644，按发行版惯例）。
package settings

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// hostsBackupPath /etc/hosts 的面板备份路径（每次保存前覆盖写入）。
// 跟随 etcHostsPath 推导（该变量在测试中可注入）。
func hostsBackupPath() string {
	return etcHostsPath + `.gopanel.bak`
}

// hostsNamePattern hosts 记录里的单个主机名：字母数字与 . _ -（比 hostname
// 校验宽松——hosts 文件常出现带下划线的内网域名，不能照搬 hostname 规则）
var hostsNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

// HostsGet 读取并解析 /etc/hosts。
func HostsGet() *settingsdata.HostsView {
	view := &settingsdata.HostsView{
		Path:     etcHostsPath,
		Writable: hostsWritable(),
		Lines:    []settingsdata.HostLine{},
		Warnings: []string{},
	}
	data, err := os.ReadFile(etcHostsPath) // #nosec G304 -- 固定系统路径
	if err != nil {
		view.Warnings = append(view.Warnings, fmt.Sprintf(`读取 %s 失败：%v`, etcHostsPath, err))
		return view
	}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		view.Lines = append(view.Lines, parseHostsLine(line))
	}
	return view
}

// HostsSave 校验并保存 /etc/hosts（先备份，原子写回）。
func HostsSave(lines []settingsdata.HostLine) (*settingsdata.HostsView, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf(`不能保存空文件：至少保留一条解析记录（如 127.0.0.1 localhost）`)
	}
	entries := 0
	build := make([]string, 0, len(lines))
	for i, l := range lines {
		switch l.Kind {
		case `entry`:
			if err := validateHostEntry(l); err != nil {
				return nil, fmt.Errorf(`第 %d 行：%v`, i+1, err)
			}
			entries++
			build = append(build, serializeHostLine(l))
		case `raw`:
			raw := strings.TrimRight(l.Raw, "\r\n")
			if strings.Compare(raw, "") == 0 {
				build = append(build, ``)
				continue
			}
			build = append(build, raw)
		default:
			return nil, fmt.Errorf(`第 %d 行：未知行类型 %q`, i+1, l.Kind)
		}
	}
	if entries == 0 {
		return nil, fmt.Errorf(`至少保留一条解析记录（如 127.0.0.1 localhost），否则本机域名解析会失效`)
	}
	content := strings.Join(build, "\n") + "\n"
	if err := hostsBackupAndWrite([]byte(content)); err != nil {
		return nil, err
	}
	return HostsGet(), nil
}

// validateHostEntry 校验一条解析记录。
func validateHostEntry(l settingsdata.HostLine) error {
	if net.ParseIP(strings.TrimSpace(l.IP)) == nil {
		return fmt.Errorf(`IP 不合法：%q`, l.IP)
	}
	if len(l.Hostnames) == 0 {
		return fmt.Errorf(`主机名不能为空`)
	}
	for _, h := range l.Hostnames {
		h = strings.TrimSpace(h)
		if strings.Compare(h, ``) == 0 {
			return fmt.Errorf(`主机名不能为空白项`)
		}
		if len(h) > 253 || !hostsNamePattern.MatchString(h) {
			return fmt.Errorf(`主机名不合法：%q（仅限字母、数字与 . _ -）`, h)
		}
	}
	if strings.ContainsAny(l.Comment, "\n\r#") {
		return fmt.Errorf(`备注不能包含换行或 # 字符`)
	}
	return nil
}

// validHostnames 批量校验主机名合法性（解析禁用行时判「能否安全启用」）。
func validHostnames(names []string) bool {
	for _, h := range names {
		if len(h) > 253 || !hostsNamePattern.MatchString(h) {
			return false
		}
	}
	return true
}

// parseHostsLine 把一行 /etc/hosts 解析为 HostLine。
func parseHostsLine(line string) settingsdata.HostLine {
	trimmed := strings.TrimSpace(line)
	if strings.Compare(trimmed, "") == 0 {
		return settingsdata.HostLine{Kind: `raw`, Raw: line}
	}
	if strings.HasPrefix(trimmed, `#`) {
		// 注释行：剥掉行首 # 后若仍是「IP + 合法主机名」形态，视为被禁用的
		// 解析记录；自由文本备注（如「# 1.2.3.4 a.com 已下线」）无法安全启用，
		// 降级为 raw 原样保留
		body := strings.TrimSpace(strings.TrimLeft(trimmed, `# `))
		left, comment := splitLineComment(body)
		fields := strings.Fields(left)
		if len(fields) >= 2 && net.ParseIP(fields[0]) != nil && validHostnames(fields[1:]) {
			return settingsdata.HostLine{
				Kind: `entry`, Enabled: false, IP: fields[0],
				Hostnames: fields[1:], Comment: comment,
			}
		}
		return settingsdata.HostLine{Kind: `raw`, Raw: line}
	}
	left, comment := splitLineComment(line)
	fields := strings.Fields(left)
	if len(fields) >= 2 && net.ParseIP(fields[0]) != nil {
		return settingsdata.HostLine{
			Kind: `entry`, Enabled: true, IP: fields[0],
			Hostnames: fields[1:], Comment: comment,
		}
	}
	return settingsdata.HostLine{Kind: `raw`, Raw: line}
}

// serializeHostLine 把解析记录还原为一行 /etc/hosts（禁用 = 行首注释）。
func serializeHostLine(l settingsdata.HostLine) string {
	line := strings.TrimSpace(l.IP) + ` ` + strings.Join(l.Hostnames, ` `)
	if strings.Compare(strings.TrimSpace(l.Comment), ``) != 0 {
		line += ` # ` + strings.TrimSpace(l.Comment)
	}
	if !l.Enabled {
		line = `# ` + line
	}
	return line
}

// splitLineComment 按「第一个 #」切出行内容与行尾备注。
func splitLineComment(line string) (string, string) {
	if idx := strings.Index(line, `#`); idx >= 0 {
		return line[:idx], strings.TrimSpace(line[idx+1:])
	}
	return line, ``
}

// hostsWritable 探测面板进程对 /etc/hosts 是否有写权限。
func hostsWritable() bool {
	f, err := os.OpenFile(etcHostsPath, os.O_WRONLY, 0o644) // #nosec G304,G302 -- 固定系统路径，探测写权限
	if err != nil {
		return false
	}
	return f.Close() == nil
}

// hostsBackupAndWrite 备份原文件（覆盖式）后原子写回。
func hostsBackupAndWrite(content []byte) error {
	orig, err := os.ReadFile(etcHostsPath) // #nosec G304 -- 固定系统路径
	if err == nil {
		if err := os.WriteFile(hostsBackupPath(), orig, 0o644); err != nil { // #nosec G306,G703 -- 备份保持 0644 // #nosec G306,G703 -- 备份保持 0644，路径由 /etc/hosts 常量派生
			return fmt.Errorf(`备份写入 %s 失败：%v`, hostsBackupPath(), err)
		}
	}
	// 临时文件建在目标同目录：rename 原子写回要求同一文件系统
	tmp, err := os.CreateTemp(filepath.Dir(etcHostsPath), `.gopanel-hosts-*`)
	if err != nil {
		return fmt.Errorf(`创建临时文件失败：%v`, err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf(`写入临时文件失败：%v`, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf(`关闭临时文件失败：%v`, err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil { // #nosec G302 -- /etc/hosts 按 POSIX 惯例为 0644，全局可读是其语义要求
		return fmt.Errorf(`设置权限失败：%v`, err)
	}
	if err := os.Rename(tmpPath, etcHostsPath); err != nil {
		return fmt.Errorf(`写回 %s 失败：%v`, etcHostsPath, err)
	}
	return nil
}
