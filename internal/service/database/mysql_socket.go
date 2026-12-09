// mysql_socket.go MySQL/MariaDB 本机 socket 探测与免密连接辅助。
//
// Debian 系 MariaDB/MySQL 的 root@localhost 默认使用 unix_socket 插件认证：
// 仅 unix socket 通道按对端进程凭据（SO_PEERCRED）免密，TCP 一律退回密码认证，
// 空密码即报 Error 1698 (28000)。面板以 root 运行即可经 socket 直接免密纳管。
//
// 这里不依赖 Service 实例、全部为纯函数，方便单测（socket 探测可用临时 unix 监听桩）。
package database

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// mysqlSocketCandidates 本机 MySQL/MariaDB socket 常见路径（按出现频率排序）。
// 探测时取第一个真实存在的 socket 文件；新增发行版路径在此追加即可。
var mysqlSocketCandidates = []string{
	`/run/mysqld/mysqld.sock`,     // Debian/Ubuntu (systemd)
	`/var/run/mysqld/mysqld.sock`, // 软链兼容
	`/tmp/mysql.sock`,             // 源码/自定义安装
	`/var/lib/mysql/mysql.sock`,   // 旧版 RPM 系
}

// isSocketAddr 地址是否以 / 开头（按 unix socket 连接）。
func isSocketAddr(addr string) bool {
	return strings.HasPrefix(strings.TrimSpace(addr), `/`)
}

// firstExistingSocket 返回 paths 中第一个真实存在且为 socket 文件的路径，
// 全不存在返回空。纯函数，便于注入临时桩做单测。
func firstExistingSocket(paths []string) string {
	for _, p := range paths {
		if strings.Compare(p, ``) == 0 {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.Mode().Type()&os.ModeSocket != 0 {
			return p
		}
	}
	return ``
}

// DetectMySQLSocket 探测本机 MySQL/MariaDB socket 路径（未探测到返回空）。
func DetectMySQLSocket() string {
	return firstExistingSocket(mysqlSocketCandidates)
}

// mysqlConnArgs 拼装 mysql 客户端连接参数（不含密码，密码走 MYSQL_PWD 环境变量）。
//
// addr 以 / 开头 → socket 连接：`-S <path> -u <user>`（端口不生效）；
// 否则 TCP：`-h <addr> -P <port> -u <user>`。
// 三个调用方（终端 / mysqldump 备份 / mysql 恢复）共用，避免重复分支。
func mysqlConnArgs(addr string, port uint, user string) []string {
	if isSocketAddr(addr) {
		return []string{`-S`, strings.TrimSpace(addr), `-u`, user}
	}
	return []string{`-h`, addr, `-P`, fmt.Sprintf(`%d`, port), `-u`, user}
}

// mysqlAuthErrNo 取 MySQL 错误码（1698 = Access denied for user ... (using password: NO)）。
func mysqlAuthErrNo(err error) (uint16, bool) {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return me.Number, true
	}
	return 0, false
}

// isMySQLAuthError 判断错误是否为 MySQL/MariaDB 认证失败（错误号 1045/1698/28000）。
// 1698/28000 是 unix_socket 免密场景的典型拒绝码；1045 为密码错误。
func isMySQLAuthError(err error) bool {
	n, ok := mysqlAuthErrNo(err)
	if !ok {
		return false
	}
	return n == 1045 || n == 1698 || n == 28000
}

// wrapMysqlAuthHint 当 MySQL/MariaDB 因免密 socket 认证失败（1698/28000）且密码为空时，
// 在原始错误上追加可操作提示：指明 root 走 unix_socket、面板探测到的 socket 路径、
// 需以 root 运行并把地址改为 socket 路径。原始错误以 %w 保留，不改变诊断语义。
// 非认证错误或非免密场景原样返回。
func wrapMysqlAuthHint(err error, sockPath, pass string) error {
	if err == nil {
		return nil
	}
	if !isMySQLAuthError(err) || strings.Compare(strings.TrimSpace(pass), ``) != 0 {
		return err
	}
	hint := "（root@localhost 走 unix_socket 免密认证：TCP 通道无法免密，请把地址改为本机 socket 路径"
	if strings.Compare(sockPath, ``) != 0 {
		hint += fmt.Sprintf("（已探测到 %s）", sockPath)
	}
	hint += "；且面板需以 root 用户运行）"
	return fmt.Errorf("%w%s", err, hint)
}
