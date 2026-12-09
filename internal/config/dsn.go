// dsn.go 数据库连接地址与 DSN 组装（纯函数，便于单测）。
package config

import (
	"fmt"
	"strconv"
	"strings"
)

// Endpoint 返回「主机:端口」形式的数据连接地址，不含类型默认端口兜底
// （用于日志展示）；端口优先级：host 中已携带的端口 > DB.Port（GOPANEL_DB_PORT / DB_PORT）。
func (d DB) Endpoint() string {
	host := strings.TrimSpace(d.Host)
	if addrHost, addrPort, ok := splitHostPort(host); ok && strings.Compare(addrPort, "") != 0 {
		return addrHost + ":" + addrPort
	}
	if d.Port > 0 {
		if strings.Compare(host, "") == 0 {
			host = "127.0.0.1"
		}
		return host + ":" + strconv.Itoa(d.Port)
	}
	return host
}

// EndpointWithDefault 在 Endpoint 未带端口时按数据库类型补默认端口
// （构建 DSN 时使用）：host 自带端口 > GOPANEL_DB_PORT > 类型默认端口。
func (d DB) EndpointWithDefault() string {
	addr := d.Endpoint()
	if _, port, ok := splitHostPort(addr); ok && strings.Compare(port, "") != 0 {
		return addr
	}
	fallback := d.DefaultPort()
	if fallback == 0 {
		return addr
	}
	if strings.Compare(addr, "") == 0 {
		addr = "127.0.0.1"
	}
	return addr + ":" + strconv.Itoa(fallback)
}

// DefaultPort 返回数据库类型的默认端口（非网络型数据库返回 0）。
func (d DB) DefaultPort() int {
	switch strings.ToLower(strings.TrimSpace(d.Type)) {
	case "postgres", "postgresql", "pgsql":
		return DefaultDBPortPostgres
	case "mysql", "mariadb", "":
		return DefaultDBPortMySQL
	default: // sqlite 等本地文件库无网络端口
		return 0
	}
}

// splitHostPort 拆分「主机:端口」，兼容 IPv6 的 [::1]:5432 写法。
func splitHostPort(addr string) (string, string, bool) {
	addr = strings.TrimSpace(addr)
	if strings.Compare(addr, "") == 0 {
		return "", "", false
	}
	if strings.HasPrefix(addr, "[") {
		end := strings.Index(addr, "]")
		if end < 0 {
			return addr, "", false
		}
		host := addr[:end+1]
		rest := strings.TrimPrefix(addr[end+1:], ":")
		return host, rest, true
	}
	if idx := strings.LastIndex(addr, ":"); idx >= 0 {
		return addr[:idx], addr[idx+1:], true
	}
	return addr, "", true
}

// DSNHostPort 返回 PostgreSQL DSN 所需的独立 host 与 port 字段。
// pgx 的 keyword/value 格式不支持 host=host:port：会把整个「主机:端口」当主机名
// 去 DNS 解析（报 "lookup 172.18.33.250:5432: no such host"），必须拆成 host= 与 port=。
// IPv6 字面量去掉方括号（[::1] → ::1），由驱动 net.JoinHostPort 自行组装。
func (d DB) DSNHostPort() (string, string) {
	host, port, _ := splitHostPort(d.EndpointWithDefault())
	return strings.TrimPrefix(strings.TrimSuffix(host, "]"), "["), port
}

// DSN 返回数据库连接串（不校验类型，供驱动使用）。
// 连接串中的密码仅在调试日志里由 RedactDSN 脱敏，正常输出不打印 DSN。
// 类型归一化由 NormalizeDBType 负责；空值按 DefaultDBType（sqlite）处理，
// sqlite 家族统一返回数据文件路径。
func (d DB) DSN() string {
	d.normalize()
	switch d.Type {
	case DriverPostgres:
		// pgx 的 keyword/value 格式不支持 host=host:port（会把整个「主机:端口」
		// 当主机名去 DNS 解析，报 "lookup 172.18.33.250:5432: no such host"），
		// 必须拆成独立的 host= 与 port= 字段
		host, port := d.DSNHostPort()
		return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
			host, port, d.User, d.Password, d.Database)
	case DriverSQLite:
		return d.Database
	default: // mysql / mariadb
		return fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=%s&parseTime=true&loc=Local",
			d.User, d.Password, d.EndpointWithDefault(), d.Database, d.Options.Charset)
	}
}

// Summary 返回脱敏的连接摘要，用于启动自检日志与排障提示。
func (d DB) Summary() string {
	d.normalize()
	switch d.Type {
	case DriverSQLite:
		return fmt.Sprintf("type=%s file=%s", d.Type, d.Database)
	default:
		return fmt.Sprintf("type=%s host=%s database=%s user=%s db.password=%s",
			d.Type, d.Host, d.Database, d.User, MaskSecret(d.Password))
	}
}
