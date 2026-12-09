// import_parse_inventory.go 通用主机清单（txt/csv）解析。
//
// 每行一台主机，字段顺序：
//
//	地址[:端口] [,或空白] [登录用户] [,] [名称] [,] [分组] [,] [备注]
//
// 以 # 开头或行内 # 之后的内容视为注释。
package bastion

import (
	"strconv"
	"strings"
)

// parseInventory 解析通用主机清单（逐行，字段可用空白或逗号分隔）
func parseInventory(content string) []*ImportedHost {
	rows := []*ImportedHost{}
	for idx, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(stripInlineComment(raw))
		if strings.Compare(line, ``) == 0 {
			continue
		}
		fields := splitInventoryFields(line)
		if len(fields) == 0 {
			continue
		}
		row := &ImportedHost{Port: importDefaultPort, Username: `root`, Line: idx + 1}
		applyInventoryFields(row, fields)
		rows = append(rows, row)
	}
	return rows
}

// applyInventoryFields 把清单字段写入记录并做基本校验
func applyInventoryFields(row *ImportedHost, fields []string) {
	host, port := splitHostPort(fields[0])
	row.Host = host
	row.Port = loadImportPort(port)
	if strings.Compare(row.Host, ``) == 0 {
		row.SkipReason = `缺少主机地址`
		return
	}
	if len(fields) > 1 && strings.Compare(strings.TrimSpace(fields[1]), ``) != 0 {
		row.Username = strings.TrimSpace(fields[1])
	}
	if len(fields) > 2 && strings.Compare(strings.TrimSpace(fields[2]), ``) != 0 {
		row.Name = strings.TrimSpace(fields[2])
	} else {
		row.Name = row.Host
	}
	if len(fields) > 3 {
		row.Group = strings.TrimSpace(fields[3])
	}
	if len(fields) > 4 {
		row.Remark = strings.TrimSpace(strings.Join(fields[4:], ` `))
	}
}

// splitInventoryFields 按逗号或连续空白切分清单行
func splitInventoryFields(line string) []string {
	if strings.Contains(line, `,`) {
		parts := strings.Split(line, `,`)
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			out = append(out, strings.TrimSpace(p))
		}
		return out
	}
	return strings.Fields(line)
}

// splitHostPort 拆分 `host:port`，缺省端口为 22
func splitHostPort(value string) (string, int) {
	value = strings.TrimSpace(value)
	// IPv6 字面量（含多个冒号且未用 [host]:port 包裹）整体视为主机地址
	if strings.Count(value, `:`) > 1 && !strings.Contains(value, `]`) {
		return value, importDefaultPort
	}
	idx := strings.LastIndex(value, `:`)
	if idx <= 0 || idx == len(value)-1 {
		return value, importDefaultPort
	}
	port, err := strconv.Atoi(value[idx+1:])
	if err != nil || port <= 0 || port > 65535 {
		return value, importDefaultPort
	}
	host := strings.TrimSpace(value[:idx])
	host = strings.TrimPrefix(strings.TrimSuffix(host, `]`), `[`)
	return host, port
}

// loadImportPort 校验端口合法性，非法时回退默认端口
func loadImportPort(port int) int {
	if port <= 0 || port > 65535 {
		return importDefaultPort
	}
	return port
}
