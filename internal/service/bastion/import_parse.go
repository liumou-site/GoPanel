// import_parse.go 主机清单文本解析。
//
// ssh_config（~/.ssh/config）示例：
//
//	Host web-01
//	    HostName 10.0.0.1
//	    Port 2222
//	    User root
//
// inventory 清单示例（每行一台，支持 # 注释与 `,`/空白 分隔）：
//
//	10.0.0.1  root  web-01  web
//	web-02.example.com:2222,deploy,web-02
package bastion

import (
	"strconv"
	"strings"
)

// importFormatKeywordSSHConfig 判定 ssh_config 的关键字
var importFormatKeywordSSHConfig = []string{`hostname`, `host `, `identityfile`, `proxyjump`}

// detectImportFormat 按内容自动识别清单格式
func detectImportFormat(content string) ImportFormat {
	lower := strings.ToLower(content)
	for _, keyword := range importFormatKeywordSSHConfig {
		if strings.Contains(lower, keyword) {
			return ImportFormatSSHConfig
		}
	}
	return ImportFormatInventory
}

// normalizeNewlines 统一换行符并去除 BOM
func normalizeNewlines(content string) string {
	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	return strings.ReplaceAll(content, "\r", "\n")
}

// parseSSHConfig 解析 OpenSSH 客户端配置中的 Host 块。
//
// 通配符 Host（如 `Host *`）与含 `!` 的排除规则不构成具体主机，直接忽略；
// 一个 Host 行可声明多台主机名，各自生成一条记录。
func parseSSHConfig(content string) []*ImportedHost {
	rows := []*ImportedHost{}
	lines := strings.Split(content, "\n")
	current := []*ImportedHost{}
	flush := func() {
		for _, row := range current {
			finalizeSSHConfigRow(row)
		}
		rows = append(rows, current...)
		current = nil
	}
	for idx, raw := range lines {
		line := strings.TrimSpace(stripInlineComment(raw))
		if strings.Compare(line, ``) == 0 {
			continue
		}
		key, value := splitConfigDirective(line)
		if strings.Compare(key, ``) == 0 {
			continue
		}
		if strings.Compare(key, `host`) == 0 {
			flush()
			for _, name := range strings.Fields(value) {
				if !isConcreteHostName(name) {
					continue
				}
				// Host 别名先作为地址占位；块内出现 HostName 时以 HostName 为准
				current = append(current, &ImportedHost{
					Name:       name,
					Host:       name,
					Port:       importDefaultPort,
					HostNameOk: false,
					Line:       idx + 1,
				})
			}
			continue
		}
		if len(current) == 0 {
			continue
		}
		applySSHConfigDirective(current, key, value)
	}
	flush()
	return rows
}

// applySSHConfigDirective 把单条 ssh_config 指令应用到当前 Host 块
func applySSHConfigDirective(current []*ImportedHost, key, value string) {
	switch key {
	case `hostname`:
		setSSHConfigField(current, func(r *ImportedHost) {
			r.Host = value
			r.HostNameOk = strings.Compare(strings.TrimSpace(value), ``) != 0
		})
	case `user`:
		setSSHConfigField(current, func(r *ImportedHost) { r.Username = value })
	case `port`:
		port, err := strconv.Atoi(value)
		if err != nil || port <= 0 || port > 65535 {
			return
		}
		setSSHConfigField(current, func(r *ImportedHost) { r.Port = port })
	case `proxyjump`, `identityfile`:
		// 堡垒机不支持跳板与本地私钥路径，记录到备注供人工确认
		appendSSHConfigRemark(current, key+`=`+value)
	}
}

// setSSHConfigField 对当前 Host 块的全部记录赋值
func setSSHConfigField(current []*ImportedHost, set func(*ImportedHost)) {
	for _, row := range current {
		set(row)
	}
}

// appendSSHConfigRemark 追加备注（保留已有内容）
func appendSSHConfigRemark(current []*ImportedHost, text string) {
	for _, row := range current {
		if strings.Compare(row.Remark, ``) == 0 {
			row.Remark = text
			continue
		}
		row.Remark += `; ` + text
	}
}

// finalizeSSHConfigRow 收尾单条记录：名称沿用 Host 别名，用户缺省为 root。
// Host 块未声明 HostName 时以别名充当地址（SSH 客户端本身即支持别名解析），
// 但别名明显不是地址（含通配符等）时标记跳过。
func finalizeSSHConfigRow(row *ImportedHost) {
	row.Host = strings.TrimSpace(row.Host)
	row.Username = strings.TrimSpace(row.Username)
	row.Name = strings.TrimSpace(row.Name)
	if strings.Compare(row.Host, ``) == 0 || !row.HostNameOk && !looksLikeAddress(row.Host) {
		row.SkipReason = `未配置 HostName`
		return
	}
	row.Port = loadImportPort(row.Port)
	if strings.Compare(row.Username, ``) == 0 {
		row.Username = `root`
	}
}

// looksLikeAddress 判断 Host 别名是否可直接当作地址使用。
// 拒绝含通配符/剔除符的别名，允许 IPv4 / IPv6 / 域名 / 带端口的地址。
func looksLikeAddress(value string) bool {
	if strings.Compare(value, ``) == 0 || strings.ContainsAny(value, `*?! `) {
		return false
	}
	return true
}

// splitConfigDirective 拆分 `Key value` / `Key=value` 形式的指令
func splitConfigDirective(line string) (key, value string) {
	idx := strings.IndexAny(line, " \t=")
	if idx < 0 {
		return strings.ToLower(line), ``
	}
	key = strings.ToLower(strings.TrimSpace(line[:idx]))
	value = strings.TrimSpace(line[idx+1:])
	value = strings.TrimSpace(strings.TrimPrefix(value, `=`))
	return key, value
}

// stripInlineComment 去掉行内注释（# 之后内容；不含引号处理，SSH 配置通常无需）
func stripInlineComment(line string) string {
	if idx := strings.Index(line, `#`); idx >= 0 {
		return line[:idx]
	}
	return line
}

// isConcreteHostName 判断 Host 别名是否为可直接导入的具体主机
func isConcreteHostName(name string) bool {
	if strings.Compare(name, ``) == 0 || strings.Compare(name, `*`) == 0 {
		return false
	}
	return !strings.ContainsAny(name, `*?!`)
}
