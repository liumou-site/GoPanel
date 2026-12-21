// system.go 系统设置域「主机名 / 时区 / 时间同步」组的数据结构。
//
// 配置（NTP 服务器列表与最近同步记录）按组存储于框架 KV（gopanel_kv），
// 键 `system.timesync`，与自定义 DNS（system.dns）同一机制。
package settings

// HostnameInfo 主机名视图（GET /manager/settings/hostname 返回）。
type HostnameInfo struct {
	// Static 静态主机名（/etc/hostname，持久）
	Static string `json:"static"` // 静态主机名
	// Transient 瞬态主机名（内核当前值，重启后回落为静态名）
	Transient string `json:"transient"` // 瞬态主机名
	// Pretty Pretty 主机名（可含空格与大小写，可为空）
	Pretty string `json:"pretty"` // Pretty 主机名
	// Applied 静态与瞬态是否一致（不一致通常是改完未重启或被运行时覆盖）
	Applied bool `json:"applied"` // 是否一致
	// Warnings 环境提示（如 /etc/hosts 中存在旧主机名映射已同步更新）
	Warnings []string `json:"warnings"` // 提示列表
}

// HostnameRequest 修改主机名请求体（POST /manager/settings/hostname）。
type HostnameRequest struct {
	// Hostname 新主机名（支持单个 label 或 FQDN）
	Hostname string `json:"hostname"` // 新主机名
}

// TimezoneInfo 时区视图（GET /manager/settings/timezone 返回）。
type TimezoneInfo struct {
	// Current 当前时区（IANA 名称，如 Asia/Shanghai）
	Current string `json:"current"` // 当前时区
	// Applied /etc/localtime 是否已指向该时区
	Applied bool `json:"applied"` // 是否一致
}

// TimezoneRequest 修改时区请求体（POST /manager/settings/timezone）。
type TimezoneRequest struct {
	// Timezone 目标时区（IANA 名称，如 Asia/Shanghai）
	Timezone string `json:"timezone"` // 目标时区
}

// TimeSyncSettings 时间同步配置（保存于 KV `system.timesync`）。
type TimeSyncSettings struct {
	// Servers NTP 服务器列表（默认 ntp.aliyun.com，可自定义，最多 3 个）
	Servers []string `json:"servers"` // NTP服务器列表
	// LastServer 最近一次成功同步使用的服务器
	LastServer string `json:"last_server"` // 最近同步服务器
	// OffsetMs 最近一次同步时的时钟偏移（毫秒，正值=本机慢）
	OffsetMs int64 `json:"offset_ms"` // 时钟偏移
	// LastSync 最近一次成功同步时间（空 = 尚未同步过）
	LastSync string `json:"last_sync"` // 最近同步时间
	// UpdatedAt 最近修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"` // 更新时间
}

// TimeState 时间与同步状态视图（GET /manager/settings/time_sync 返回）。
type TimeState struct {
	// Now 本机当前时间（本地时区）
	Now string `json:"now"` // 当前时间
	// UTC 当前 UTC 时间
	UTC string `json:"utc"` // UTC 时间
	// Timezone 当前时区
	Timezone string `json:"timezone"` // 当前时区
	// NTPActive 系统 NTP 自动同步是否开启（timedatectl show 的 NTP 属性）
	NTPActive bool `json:"ntp_active"` // 系统NTP同步
	// NTPService 系统 NTP 服务（systemd-timesyncd / chronyd 等，空 = 未知）
	NTPService string `json:"ntp_service"` // NTP服务
	// Settings 已保存的同步配置与最近同步记录
	Settings TimeSyncSettings `json:"settings"` // 配置与记录
	// Warnings 环境提示（如同步时关闭了系统 NTP 自动同步）
	Warnings []string `json:"warnings"` // 提示列表
}

// TimeSyncRequest 手动同步时间请求体（POST /manager/settings/time_sync）。
type TimeSyncRequest struct {
	// Servers NTP 服务器列表（留空使用已保存配置；均无时用默认 ntp.aliyun.com）
	Servers []string `json:"servers"` // NTP服务器列表
}

// TimeSyncTestRequest NTP 连通性测试请求体（POST /manager/settings/time_sync/test）。
type TimeSyncTestRequest struct {
	// Server 待测试的 NTP 服务器（host 或 host:port）
	Server string `json:"server"` // NTP服务器
}

// TimeSyncTestTaskResponse NTP 测试后台任务创建结果（POST /manager/settings/time_sync/test 返回）。
type TimeSyncTestTaskResponse struct {
	// TaskID 后台任务 ID（前端轮询 /tasks/{id} 获取测试结果与日志）
	TaskID string `json:"task_id"` // 任务ID
}
