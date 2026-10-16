// forward_types.go 端口转发的引擎常量与哨兵错误。
//
// 旧版这里定义 ForwardManager 接口（iptables/nftables 两种 nat 后端）。
// socat 方案下转发由「socat 进程 / systemd unit」承载，与内核 nat 后端
// 彻底解耦，接口随之废弃；仅保留错误哨兵供 handler 映射 HTTP 状态。
package firewall

import (
	"errors"
)

// 转发引擎标识。
const (
	// EngineSocat 端口转发引擎（每条规则一个 socat 进程或一个 systemd unit）
	EngineSocat = `socat`
)

// 启停动作（POST /firewall/forwards/operate 的 action）。
const (
	// ForwardActionStart 启动规则（拉起 socat / unit）
	ForwardActionStart = `start`
	// ForwardActionStop 停止规则（保留存档，释放源端口）
	ForwardActionStop = `stop`
)

// 端口转发哨兵错误。
var (
	// ErrSocatMissing 主机未安装 socat（不给安装提示，用户不知道装什么）
	ErrSocatMissing = errors.New(`未检测到 socat，请先安装：Debian/Ubuntu 执行 apt install socat，RHEL/CentOS 执行 yum install socat`)
	// ErrPortInUse 源端口已被本机其他进程监听（附占用者信息，见调用方包装）
	ErrPortInUse = errors.New(`源端口已被其他进程监听`)
	// ErrForwardNotFound 转发规则不存在（按 uuid 寻址失败）
	ErrForwardNotFound = errors.New(`端口转发规则不存在`)
	// ErrInvalidAction 启停动作非法
	ErrInvalidAction = errors.New(`启停动作只能为 start / stop`)
)
