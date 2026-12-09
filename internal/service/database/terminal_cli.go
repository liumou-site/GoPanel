// terminal_cli.go 数据库命令行客户端的启动参数组装（不落密码到 argv）。
//
// 各客户端的「不暴露密码」姿势不同，这里逐个按最稳妥的那一档处理：
//   - MySQL/MariaDB：MYSQL_PWD 环境变量（官方文档认可，ps 不可见）
//   - PostgreSQL：临时 PGPASSFILE（0600），psql 读它即免交互，比 PGPASSWORD 更
//     收敛——环境变量会被同用户的其它进程读到，密钥文件只有属主可读
//   - Redis：REDISCLI_AUTH 环境变量（redis-cli 官方支持）
//   - MongoDB：临时 .mongorc.js（mongosh 启动即执行，内部 db.auth）
package database

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// 各类型的宿主机客户端候选（绝对路径优先，其次按 PATH 查）。
var hostCliCandidates = map[string][]string{
	database.TypeMySQL:      {`/usr/bin/mysql`, `/usr/local/mysql/bin/mysql`, `mysql`},
	database.TypePostgresql: {`/usr/bin/psql`, `/usr/local/pgsql/bin/psql`, `psql`},
	database.TypeRedis:      {`/usr/bin/redis-cli`, `/usr/local/bin/redis-cli`, `redis-cli`},
	database.TypeMongodb:    {`/usr/bin/mongosh`, `/usr/local/bin/mongosh`, `mongosh`},
}

// hostCliPath 返回宿主机上可用的客户端路径（探测不到返回空）。
func hostCliPath(dbType string) string {
	for _, p := range hostCliCandidates[dbType] {
		if strings.Compare(gcsexec.LookPath(p), ``) != 0 {
			return gcsexec.LookPath(p)
		}
	}
	return ``
}

// hostConn 宿主机实例的连接要素（applyHostCliArgs 的入参）。
type hostConn struct {
	dbType  string // 数据库类型（归一化后）
	host    string // 连接地址
	port    uint   // 连接端口
	user    string // 账号
	initial string // 初始库
	pass    string // 密码明文
}

// applyHostCli 为宿主机 PTY 通道填充客户端启动参数（客户端缺失时留空 = 只给 Shell）。
func applyHostCli(p *terminalParams, item *database.Database, dbType, pass string) {
	cli := hostCliPath(dbType)
	if strings.Compare(cli, ``) == 0 {
		return
	}
	host := item.Address
	if strings.Compare(host, ``) == 0 {
		host = `127.0.0.1`
	}
	port := item.Port
	if port == 0 {
		port = DefaultPort(dbType)
	}
	p.CliPath = cli
	applyHostCliArgs(p, hostConn{
		dbType: dbType, host: host, port: port,
		user: item.Username, initial: item.InitialDB, pass: pass,
	})
}

// pgConn PG 密钥文件的连接要素（pgPassFile 的入参）。
type pgConn struct {
	host string // 连接地址
	port uint   // 连接端口
	user string // 账号
	db   string // 数据库名（空则退 postgres）
	pass string // 密码明文
}

// applyHostCliArgs 按类型组装客户端 argv 与环境变量（密码一律不进 argv）。
func applyHostCliArgs(p *terminalParams, c hostConn) {
	switch c.dbType {
	case database.TypeMySQL:
		args := mysqlConnArgs(c.host, c.port, c.user)
		if strings.Compare(c.initial, ``) != 0 {
			args = append(args, c.initial)
		}
		p.CliArgs = args
		if strings.Compare(c.pass, ``) != 0 {
			p.CliEnv = []string{`MYSQL_PWD=` + c.pass}
		}
	case database.TypePostgresql:
		args := []string{`-h`, c.host, `-p`, fmt.Sprintf(`%d`, c.port), `-U`, c.user}
		if strings.Compare(c.initial, ``) != 0 {
			args = append(args, `-d`, c.initial)
		}
		p.CliArgs = args
		if pf := pgPassFile(pgConn{
			host: c.host, port: c.port, user: c.user, db: c.initial, pass: c.pass,
		}); pf != nil {
			p.CliEnv = []string{`PGPASSFILE=` + pf.Path}
			p.CliFile = pf
		}
	case database.TypeRedis:
		p.CliArgs = []string{`-h`, c.host, `-p`, fmt.Sprintf(`%d`, c.port)}
		if strings.Compare(c.pass, ``) != 0 {
			p.CliEnv = []string{`REDISCLI_AUTH=` + c.pass}
		}
	case database.TypeMongodb:
		// 认证交给临时 .mongorc.js（mongosh 启动即执行），argv 只带地址与账号：
		// --password 后面跟空值会让 mongosh 停在密码提示上，索性不给这个参数
		args := []string{`--host`, c.host, `--port`, fmt.Sprintf(`%d`, c.port)}
		if strings.Compare(c.user, ``) != 0 {
			args = append(args, `--username`, c.user,
				`--authenticationDatabase`, authDatabase(c.initial))
			p.CliFile = mongoRCFile(c.user, c.pass, authDatabase(c.initial))
			p.CliEnv = []string{`MONGOSH_DISABLE_TELEMETRY=true`}
		}
		p.CliArgs = args
	}
}

// authDatabase MongoDB 认证库（初始库为空时退 admin）。
func authDatabase(initial string) string {
	if strings.Compare(strings.TrimSpace(initial), ``) == 0 {
		return `admin`
	}
	return initial
}

// pgPassFile 生成 PG 密钥文件内容（*.pgpass 的 5 段格式，密码内的 : 与 \ 需转义）。
// 返回的 Path 为空表示「路径待定」（容器内需先探明 HOME）。
func pgPassFile(c pgConn) *cliConfigFile {
	if strings.Compare(c.pass, ``) == 0 {
		return nil
	}
	esc := func(v string) string {
		v = strings.ReplaceAll(v, `\`, `\\`)
		return strings.ReplaceAll(v, `:`, `\:`)
	}
	dbName := c.db
	if strings.Compare(strings.TrimSpace(dbName), ``) == 0 {
		dbName = `postgres`
	}
	line := strings.Join([]string{esc(c.host), fmt.Sprintf(`%d`, c.port), esc(dbName), esc(c.user), esc(c.pass)}, `:`) + "\n"
	return &cliConfigFile{Path: hostTempPath(`pgpass`), Content: line}
}

// mongoRCFile 生成 mongosh 启动脚本（连上后立即认证）。
func mongoRCFile(user, pass, authDB string) *cliConfigFile {
	body := fmt.Sprintf("db.getSiblingDB(%s).auth(%s, %s);\n", jsString(authDB), jsString(user), jsString(pass))
	return &cliConfigFile{Path: hostTempPath(`mongorc.js`), Content: body}
}

// jsString 转义成 JS 字符串字面量（JSON 双引号形式，密码里的引号/反斜杠都安全）。
func jsString(v string) string {
	return strconv.Quote(v)
}

// hostTempPath 宿主侧临时文件路径（0600 落盘，会话结束时删除）。
func hostTempPath(name string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf(`gopanel-dbterm-%d-%d-%s`, os.Getpid(), time.Now().UnixNano(), name))
}
