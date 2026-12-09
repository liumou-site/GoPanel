// redact.go 日志脱敏工具（连接串与密码），避免启动自检日志泄漏凭据。
//
// RedactDSN 用于「给日志看」的连接串，MaskSecret 用于单值脱敏；
// 二者都不参与配置解析与建连。
package config

import (
	"fmt"
	"regexp"
	"strings"
)

// RedactDSN 对连接串脱敏（密码替换为 ****），用于日志输出。
// SQLite 直接返回文件路径（不含凭据）。
func RedactDSN(dsn string) string {
	if strings.Compare(dsn, "") == 0 {
		return ""
	}
	// key=value 形式（PostgreSQL）
	out := regexp.MustCompile(`(?i)(password\s*=\s*)\S+`).ReplaceAllString(dsn, `${1}****`)
	// URL 形式（mysql / mariadb）：user:password@tcp(host)/db
	out = regexp.MustCompile(`^([^:@/]+):[^@]*@`).ReplaceAllString(out, `${1}:****@`)
	return out
}

// MaskSecret 对密码等敏感值脱敏：空值返回 "(empty)"，其余返回 ****（附长度）。
func MaskSecret(v string) string {
	if strings.Compare(v, "") == 0 {
		return "(empty)"
	}
	return fmt.Sprintf("****(len=%d)", len(v))
}
