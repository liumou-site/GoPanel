// Package enum 跨域复用的枚举值类型（开关 / 启停 / 在线 / 四层协议 / 动作）。
//
// 这些取值在多个域里语义完全一致（proxy 站点开关、upstream 健康检查、
// firewall 转发协议等），集中定义一份即可避免各域各写一套字符串常量。
package enum

// Switch 开关状态（on / off）。
type Switch string

// 开关取值
const (
	// On 开启
	On Switch = `on`
	// Off 关闭
	Off Switch = `off`
)

// IsOn 是否开启。
func (s Switch) IsOn() bool { return s == On }

// Valid 是否为本类型接受的取值（on / off）。
func (s Switch) Valid() bool { return s == On || s == Off }

// Status 资源启停状态（enabled / disabled）。
type Status string

// 启停取值
const (
	// Enabled 已启用
	Enabled Status = `enabled`
	// Disabled 已停用
	Disabled Status = `disabled`
)

// IsEnabled 是否启用（空值按启用处理，与新建默认值一致）。
func (s Status) IsEnabled() bool { return s == Enabled || len(s) == 0 }

// Online 在线状态（on / off / unknown）。
type Online string

// 在线取值
const (
	// OnlineOn 在线
	OnlineOn Online = `on`
	// OnlineOff 离线
	OnlineOff Online = `off`
	// OnlineUnknown 未知（尚未探测）
	OnlineUnknown Online = `unknown`
)

// L4 四层协议（tcp / udp / all）。
type L4 string

// 四层协议取值
const (
	// TCP 仅 TCP
	TCP L4 = `tcp`
	// UDP 仅 UDP
	UDP L4 = `udp`
	// Both TCP 与 UDP 同时
	Both L4 = `all`
)

// Action 启停动作（start / stop）。
type Action string

// 动作取值
const (
	// Start 启动
	Start Action = `start`
	// Stop 停止
	Stop Action = `stop`
)
