// Package servicemgr 系统服务管理（systemd 服务状态与生命周期）。
//
// 设计目标：
//   - 集中查看宿主机中的 systemd 服务状态，首期覆盖 NGINX 与 Caddy，
//     后续可经 catalog 扩展 MySQL、Redis 等；
//   - 状态查询：是否安装、运行状态（active/inactive/failed）、开机自启、版本号；
//   - 生命周期操作：start / stop / restart / reload / enable / disable
//     （操作白名单校验，防止任意命令注入）。
//
// 纯命令行实现，不依赖 CGO；部署形态为二进制宿主机安装，命令直接在本机执行
// （与 SSH 管理、防火墙模块一致）。
//
// 数据结构统一收敛在 internal/model/servicemgr（四文件分块），本包直接引用。
package servicemgr

import (
	"errors"
	"time"
)

// 默认命令执行超时（systemctl 查询/操作均为轻量命令，超时即视为异常）
const defaultTimeout = 15 * time.Second

// ErrNotAvailable 当前环境未检测到 systemd，服务管理不可用
var ErrNotAvailable = errors.New(`当前环境未检测到 systemd，无法管理服务`)

// ErrInvalidInput 参数不合法（服务名或操作不在白名单内）
var ErrInvalidInput = errors.New(`参数不合法`)

// ErrNotFound 服务不在管理清单内或未安装
var ErrNotFound = errors.New(`服务不存在`)
