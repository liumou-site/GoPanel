// transfer.go 系统配置（面板设置）导入导出：配置包、预览计划与应用结果结构。
//
// 为什么单独定义一套结构而不复用运行期模型：导出必须只带**可迁移的配置值**，
// 而运行期模型里有 UpdatedAt、上次同步服务器 / 偏移、上传文件名等本机状态。
// 把它们带进包里，换一台机器导入就会出现「导入完显示时间不同步」「背景图指向
// 对方的文件」这类看起来像 bug 的残留。因此这里逐项重建最小字段集。
//
// 覆盖范围刻意只到「面板设置」：安全入口、IP 白名单、宿主机终端安全码、
// 堡垒机凭据、API 密钥一律不导出（见服务层的 Excluded 说明），
// config.toml 里的白名单类配置只能由宿主机 shell 修改，也不在包内。
package settings

const (
	// TransferKind 配置包标识（导入时据此拒绝无关 JSON）
	TransferKind = `gopanel-settings`
	// TransferVersion 配置包版本（结构不兼容升级时递增，导入侧按版本拒绝）
	TransferVersion = 1
	// TransferMaxBytes 导入包大小上限：纯文本配置，1MB 已远超实际需要
	TransferMaxBytes = 1 << 20
	// TransferFileNamePrefix 导出文件名前缀（后接时间戳）
	TransferFileNamePrefix = `gopanel-settings-`
)

// 配置项键：导入时按项应用，前端也按它勾选。
const (
	// TransferKeyAccess 访问地址
	TransferKeyAccess = `access`
	// TransferKeyDNS 自定义 DNS
	TransferKeyDNS = `dns`
	// TransferKeyLoginBg 登录背景
	TransferKeyLoginBg = `login_bg`
	// TransferKeyTimeSync 时间同步
	TransferKeyTimeSync = `time_sync`
	// TransferKeyImageMirror 镜像站
	TransferKeyImageMirror = `image_mirror`
)

// 预览动作（单个配置项的结论）。
const (
	// TransferActionUpdate 包内值与本机不同，可导入
	TransferActionUpdate = `update`
	// TransferActionSame 包内值与本机一致，无需导入
	TransferActionSame = `same`
	// TransferActionSkip 跳过（包内无此项 / 本机缺少前置条件 / 校验不通过）
	TransferActionSkip = `skip`
)

// TransferDoc 配置包（导出产物，也是导入的输入）。
type TransferDoc struct {
	// Kind 固定为 gopanel-settings
	Kind string `json:"kind"`
	// Version 配置包版本
	Version int `json:"version"`
	// ExportedAt 导出时间（Unix 秒，仅作展示）
	ExportedAt int64 `json:"exported_at"`
	// PanelVersion 导出时的面板版本（仅作展示）
	PanelVersion string `json:"panel_version"`
	// Source 导出源信息（仅参考，导入时不参与任何判断）
	Source TransferSource `json:"source"`
	// Settings 可迁移配置项（nil = 包内不含该项）
	Settings TransferSettings `json:"settings"`
	// Excluded 明确不导出的项及原因（导入时原样展示，避免「以为导全了」）
	Excluded []string `json:"excluded"`
}

// TransferSource 导出源信息。
type TransferSource struct {
	// DBType 数据库类型（非 sqlite 时提示业务数据不在本包内）
	DBType string `json:"db_type"`
	// OS 操作系统
	OS string `json:"os"`
	// Arch 架构
	Arch string `json:"arch"`
}

// TransferSettings 可迁移配置项集合。
type TransferSettings struct {
	// Access 访问地址
	Access *TransferAccess `json:"access,omitempty"`
	// DNS 自定义 DNS
	DNS *TransferDNS `json:"dns,omitempty"`
	// LoginBg 登录背景
	LoginBg *TransferLoginBg `json:"login_bg,omitempty"`
	// TimeSync 时间同步（仅服务器列表，不含上次同步记录）
	TimeSync *TransferTimeSync `json:"time_sync,omitempty"`
	// ImageMirror 镜像站
	ImageMirror *TransferImageMirror `json:"image_mirror,omitempty"`
}

// TransferAccess 访问地址配置项。
type TransferAccess struct {
	// Address 面板访问地址（协议 + 主机[:端口]，留空表示未配置）
	Address string `json:"address"`
}

// TransferDNS 自定义 DNS 配置项。
type TransferDNS struct {
	// Enabled 是否启用自定义 DNS
	Enabled bool `json:"enabled"`
	// Servers DNS 服务器地址列表
	Servers []string `json:"servers"`
}

// TransferLoginBg 登录背景配置项。
type TransferLoginBg struct {
	// Enabled 是否启用自定义登录背景
	Enabled bool `json:"enabled"`
	// Source 背景来源：url=外链 / upload=本地上传
	Source string `json:"source"`
	// URL 外链地址（source=url 时有效）
	URL string `json:"url"`
	// File 本地上传的文件名（source=upload 时有效；图片文件不在包内）
	File string `json:"file"`
	// Mask 遮罩浓度（0-100）
	Mask int `json:"mask"`
}

// TransferTimeSync 时间同步配置项。
type TransferTimeSync struct {
	// Servers NTP 服务器列表
	Servers []string `json:"servers"`
}

// TransferImageMirror 镜像站配置项。
type TransferImageMirror struct {
	// Mirrors 面板加速镜像池（主机[:端口] 列表）
	Mirrors []string `json:"mirrors"`
	// Custom 镜像池是否由用户手动管理（false=使用自动站点池）
	Custom bool `json:"custom"`
}

// TransferItem 单个配置项的预览结论。
type TransferItem struct {
	// Key 配置项键
	Key string `json:"key"`
	// Label 中文名
	Label string `json:"label"`
	// Action update / same / skip
	Action string `json:"action"`
	// Reason 跳过原因（Action=skip 时必有）
	Reason string `json:"reason,omitempty"`
	// Current 本机当前值摘要（展示用）
	Current string `json:"current"`
	// Incoming 包内值摘要（展示用）
	Incoming string `json:"incoming"`
	// Selected 默认是否勾选（仅 update 为 true）
	Selected bool `json:"selected"`
}

// TransferPlan 预览结果。
type TransferPlan struct {
	// Kind 配置包标识
	Kind string `json:"kind"`
	// Version 配置包版本
	Version int `json:"version"`
	// ExportedAt 导出时间（Unix 秒）
	ExportedAt int64 `json:"exported_at"`
	// PanelVersion 导出的面板版本
	PanelVersion string `json:"panel_version"`
	// Source 导出源信息
	Source TransferSource `json:"source"`
	// Items 逐项结论
	Items []TransferItem `json:"items"`
	// Excluded 不导出的项及原因
	Excluded []string `json:"excluded"`
	// Warnings 提示（不阻断导入）
	Warnings []string `json:"warnings"`
	// Applicable 是否存在可应用项（无该项时前端禁用「应用」按钮）
	Applicable bool `json:"applicable"`
}

// TransferResult 应用结果。
type TransferResult struct {
	// Applied 已应用的配置项键
	Applied []string `json:"applied"`
	// Failed 应用失败项（校验已通过，失败通常是落库 / 系统调用出错）
	Failed []TransferFailure `json:"failed"`
	// Warnings 提示（如 DNS 已写入但 resolv.conf 被系统托管）
	Warnings []string `json:"warnings"`
}

// TransferFailure 单个配置项的应用失败详情。
type TransferFailure struct {
	// Key 配置项键
	Key string `json:"key"`
	// Label 中文名
	Label string `json:"label"`
	// Reason 失败原因（可读原文）
	Reason string `json:"reason"`
}
