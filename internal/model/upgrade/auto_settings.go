// auto_settings.go 闲时自动更新设置（升级页「自动更新」卡片）的领域结构体。
//
// 配置持久化于框架 KV（system.upgrade_auto）：启用开关 + 检测时间窗。
// 更新通道不在此存储——面板已有全局更新通道（stable / dev，持久化于
// 配置目录 upgrade_channel.json），闲时自动更新与手动检查共用同一通道。
package upgrade

import "strings"

const (
	// DefaultUpgradeAutoWindowStart 默认检测窗口起点（本地时间 00:00）
	DefaultUpgradeAutoWindowStart = `00:00`
	// DefaultUpgradeAutoWindowEnd 默认检测窗口终点（本地时间 06:00）
	DefaultUpgradeAutoWindowEnd = `06:00`
)

// UpgradeAutoSettings 闲时自动更新设置。
type UpgradeAutoSettings struct {
	// Enabled 是否启用：检测窗口内发现新版本时自动下载升级包并替换重启
	Enabled bool `json:"enabled"`
	// WindowStart 检测窗口起点（HH:MM，本地时区）
	WindowStart string `json:"window_start"`
	// WindowEnd 检测窗口终点（HH:MM，本地时区；早于起点表示跨午夜窗口）
	WindowEnd string `json:"window_end"`
	// UpdatedAt 最近一次修改时间（Unix 秒）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveUpgradeAutoSettingsRequest 保存闲时自动更新设置的请求体。
type SaveUpgradeAutoSettingsRequest struct {
	Enabled     bool   `json:"enabled"`
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
}

// NormalizeUpgradeAutoWindow 归一化检测窗口：空 / 非法 HH:MM 回退默认值
// （00:00-06:00）。仅校验格式，不限制起止先后（支持跨午夜窗口）。
func NormalizeUpgradeAutoWindow(start, end string) (string, string) {
	return normalizeUpgradeAutoTime(start, DefaultUpgradeAutoWindowStart),
		normalizeUpgradeAutoTime(end, DefaultUpgradeAutoWindowEnd)
}

// normalizeUpgradeAutoTime 校验单个 HH:MM 时刻：合法原样返回（收敛空白），
// 非法回退 fallback。要求零填充两位（07:30 合法，7:30 不合法）。
func normalizeUpgradeAutoTime(value, fallback string) string {
	v := strings.TrimSpace(value)
	if len(v) != 5 || v[2] != ':' {
		return fallback
	}
	h, m := v[:2], v[3:]
	if !isTwoDigits(h) || !isTwoDigits(m) {
		return fallback
	}
	if h[0] > '2' || (h[0] == '2' && h[1] > '3') || m[0] > '5' {
		return fallback
	}
	return v
}

// isTwoDigits 判断是否为两位 ASCII 数字。
func isTwoDigits(s string) bool {
	return len(s) == 2 && s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9'
}
