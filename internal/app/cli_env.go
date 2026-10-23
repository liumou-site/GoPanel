// cli_env.go 启动参数解析用到的环境变量与裸词判定工具。
//
// 从 cli.go 拆出：解析主流程（优先级 + 未知参数忽略规则）是排障第一现场，
// 应保持短小；这些纯函数没有状态，单独成文不损可读性。
package app

import (
	"os"
	"strings"
)

// looksLikeCommand 判断一个无横线裸词是否「像一条命令 / 选项名」：
// 只含字母与内部横线（uninstall、reset-entry）。
// 含数字、点、斜杠、等号的一律按历史遗留值看待（12395、0.0.0.0、/opt/gopanel），
// 静默忽略即可——容器里这类参数很常见，不该为它们刷告警。
func looksLikeCommand(token string) bool {
	if token == "" || strings.HasPrefix(token, "-") {
		return false
	}
	for _, r := range token {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-':
		default:
			return false
		}
	}
	return true
}

// firstEnv 返回第一个非空环境变量的值。
func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

// envBool 判断环境变量是否为真值：1 / true / yes / on / y / t（不区分大小写）。
func envBool(key string) bool {
	return envBoolValue(os.Getenv(key))
}

// envBoolValue 解析真值字面量。
func envBoolValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on", "y", "t":
		return true
	}
	return false
}
