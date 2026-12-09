// db.go 数据库配置结构与类型归一化（DB/Options、驱动标识、默认端口）。
//
// DSN 组装与地址拼接见 dsn.go；脱敏工具见 redact.go。
package config

import (
	"fmt"
	"net"
	"strings"
)

// 支持的数据库类型（归一化后的驱动标识）
const (
	DriverMySQL    = "mysql"
	DriverPostgres = "postgres"
	DriverSQLite   = "sqlite"
)

// NormalizeDBType 归一化数据库类型：统一小写与别名，空值回退默认类型（SQLite）。
// 返回 DriverMySQL / DriverPostgres / DriverSQLite 之一。
func NormalizeDBType(t string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "":
		return DefaultDBType, nil
	case "mysql", "mariadb":
		return DriverMySQL, nil
	case "postgres", "postgresql", "pgsql":
		return DriverPostgres, nil
	case "sqlite", "sqlite3":
		return DriverSQLite, nil
	default:
		return "", fmt.Errorf("不支持的数据库类型 %q（可选值: mysql / mariadb / postgres / sqlite；"+
			"对应环境变量 GOPANEL_DB_TYPE）", t)
	}
}

// DB 数据库配置
type DB struct {
	// Type 数据库类型：mysql / mariadb / postgres / sqlite（空值默认 sqlite）
	Type string `mapstructure:"type"`
	// User 数据库登录用户名
	User string `mapstructure:"user"`
	// Password 数据库登录密码（日志中脱敏）
	Password string `mapstructure:"password"`
	// Host 数据库主机地址（可带端口，如 127.0.0.1:3306）
	Host string `mapstructure:"host"`
	// Port 数据库端口，可单独设置（GOPANEL_DB_PORT / DB_PORT）；
	// 未设置时按类型补默认端口（MySQL / MariaDB 3306、PostgreSQL 5432）
	Port int `mapstructure:"port"`
	// Database 数据库名（SQLite 时为数据文件路径）
	Database string `mapstructure:"database"`
	// File 兼容历史配置键 [db].file（旧版 install.sh 生成的 sqlite 数据文件路径，
	// 与 database 等价）。不识别该键会让老部署的路径被静默忽略、回退到相对默认
	// 路径 data/gopanel.db——服务模式靠 systemd 工作目录碰巧读对，而 -rp 等
	// 排障命令在任意目录执行时会读到另一个空库，报「未找到任何用户」。
	// database 优先，仅在其为空时兜底。
	File string `mapstructure:"file"`
	// Prefix 数据表前缀（为空时不加前缀）
	Prefix string `mapstructure:"prefix"`
	// Debug 是否开启 SQL 调试日志
	Debug bool `mapstructure:"debug"`
	// Options 驱动附加选项（如 [db.options] charset = "utf8mb4"）
	Options Options `mapstructure:"options"`
}

// Options 数据库驱动附加选项
type Options struct {
	// Charset MySQL / MariaDB 字符集，默认 utf8mb4（PostgreSQL 忽略）
	Charset string `mapstructure:"charset"`
}

// normalize 补齐数据库连接字段的默认值：host 端口、SQLite 数据文件、字符集。
// 单独抽出的目的是让 DSN() 在未经 Validate 时也保持可用。
func (d *DB) normalize() {
	if strings.Compare(d.Type, "") == 0 {
		d.Type = DefaultDBType
	}
	if t, err := NormalizeDBType(d.Type); err == nil {
		d.Type = t
	}
	if strings.Compare(d.Type, DriverSQLite) == 0 {
		// 历史配置键 file 兜底：database 为空时沿用旧键路径（见 DB.File 注释）
		if strings.Compare(d.Database, "") == 0 {
			d.Database = strings.TrimSpace(d.File)
		}
		if strings.Compare(d.Database, "") == 0 {
			d.Database = DefaultSQLiteFile
		}
		return
	}
	d.Host = hostWithPort(d.Host, d.Port, d.DefaultPort())
	if strings.Compare(d.Options.Charset, "") == 0 {
		d.Options.Charset = "utf8mb4"
	}
}

// hostWithPort 组合主机与端口：
//   - host 已带端口（127.0.0.1:5432 / [::1]:5432）时原样返回
//   - 否则拼上显式端口（GOPANEL_DB_PORT / DB_PORT），未设置则补该类型默认端口
//     （历史行为：MySQL 127.0.0.1:3306 / PostgreSQL 127.0.0.1:5432）
func hostWithPort(host string, port, defaultPort int) string {
	host = strings.TrimSpace(host)
	if strings.Compare(host, "") == 0 {
		return fmt.Sprintf("127.0.0.1:%d", pickPort(port, defaultPort))
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	// 仅当 host 本身不含端口时才拼接：net.SplitHostPort 失败并不代表没有端口，
	// 需再判一次「末尾是否为 :数字」——IPv6 字面量会走前一个分支的 [::1] 形式。
	if !hasPortSuffix(host) {
		return fmt.Sprintf("%s:%d", host, pickPort(port, defaultPort))
	}
	return host
}

// hasPortSuffix 判断地址是否以 ":端口" 结尾（IPv6 需为 [...] 形式）。
func hasPortSuffix(host string) bool {
	i := strings.LastIndex(host, ":")
	if i <= 0 {
		return false
	}
	port := host[i+1:]
	if strings.Compare(port, "") == 0 {
		return false
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// pickPort 端口取值：显式 port > 类型默认端口
func pickPort(port, defaultPort int) int {
	if port > 0 {
		return port
	}
	if defaultPort > 0 {
		return defaultPort
	}
	return DefaultDBPortMySQL
}
