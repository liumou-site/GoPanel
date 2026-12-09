// host_adopt_conn.go 宿主机安装实例的连接候选解析与逐个试连。
//
// 背景：Debian 系 MariaDB/MySQL 的 root@localhost 默认 unix_socket 认证，
// 仅本机 socket 通道免密，TCP 一律 1698。宿主机安装的「一键纳管」不能写死
// 127.0.0.1（必 1698），也不能盲写 socket（部分环境 TCP 密码登录才通）。
// 这里按「免密 socket 优先 / 有密码 TCP 优先」给出有序候选，逐个 Create
// （每次内部先连接校验后落库，失败不写脏数据），首个连通即返回。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// hostAdoptAddresses 返回 host 实例的连接候选地址（有序，首个连通即采用）。
//
//   - mysql/mariadb 免密：探测到 socket → [socket, 127.0.0.1]，否则 [127.0.0.1]；
//   - mysql/mariadb 有密码：TCP 优先兜底 socket → [127.0.0.1, socket]；
//   - 其它类型（PG/Redis/Mongo）：仅 [127.0.0.1]（socket 不适用，不误入）。
func hostAdoptAddresses(dbType, password, detectedSocket string) []string {
	const tcp = `127.0.0.1`
	socket := strings.TrimSpace(detectedSocket)
	switch database.NormalizeType(dbType) {
	case database.TypeMySQL, database.TypeMariaDB:
		if strings.Compare(strings.TrimSpace(password), ``) == 0 {
			if strings.Compare(socket, ``) != 0 {
				return []string{socket, tcp}
			}
			return []string{tcp}
		}
		// 有密码：TCP 优先，socket 兜底（unix_socket 认证会忽略密码）
		if strings.Compare(socket, ``) != 0 {
			return []string{tcp, socket}
		}
		return []string{tcp}
	default:
		return []string{tcp}
	}
}

// adoptHostNative 对宿主机安装实例按候选地址逐个尝试纳管，返回首个成功的实例视图。
// 每次尝试都走 Service.Create（先连接校验后落库，失败不产生脏数据）；
// 全部失败返回最后一个错误（已含可读的诊断信息）。
func (s *Service) adoptHostNative(base *database.DatabaseCreate, detectedSocket string) (*database.DatabaseView, error) {
	addrs := hostAdoptAddresses(base.Type, base.Password, detectedSocket)
	var lastErr error
	for _, addr := range addrs {
		cand := *base
		cand.Address = addr
		view, err := s.Create(&cand)
		if err == nil {
			return view, nil
		}
		lastErr = err
	}
	return nil, lastErr
}
