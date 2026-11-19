// Responses.go 软件升级域的读操作响应体（出参）。
package upgrade

// ProgressResponse 升级进度轮询响应（GET /upgrade/progress）。
type ProgressResponse struct {
	Progress    Progress `json:"progress"`     // 进度
	HasPending  bool     `json:"has_pending"`  // 是否存在待生效的升级包
	PendingPath string   `json:"pending_path"` // 待替换文件路径
}

// Info 一次更新检查的结果。
type Info struct {
	CurrentVersion string `json:"current_version"` // 当前版本号
	LatestVersion  string `json:"latest_version"`  // 最新版本号（开发通道取发布附件的实际版本，未提供时兜底 dev）
	HasUpdate      bool   `json:"has_update"`      // 是否有新版本
	Ignored        bool   `json:"ignored"`         // 该版本是否被用户忽略
	Prerelease     bool   `json:"prerelease"`      // 是否预发布（tag 含 - 后缀）
	ReleaseNotes   string `json:"release_notes"`   // 发布说明
	ReleaseURL     string `json:"release_url"`     // 发布页面地址
	DownloadURL    string `json:"download_url"`    // 可下载的附件地址（空表示需手动下载）
	AssetName      string `json:"asset_name"`      // 附件文件名
	Package        string `json:"package"`         // 发行包标识（free / pro）
	Method         string `json:"method"`          // 更新方式：binary / docker / manual
	TargetPath     string `json:"target_path"`     // 二进制模式下的目标路径
	Message        string `json:"message"`         // 面向用户的提示文案
	CheckedAt      int64  `json:"checked_at"`      // 检查时间（Unix 秒）
	Source         string `json:"source"`          // 版本数据来源：cnb_api（CNB 平台 Releases 接口）
	Channel        string `json:"channel"`         // 本次检测使用的更新通道：stable（稳定版）/ dev（开发版）
	ChannelLabel   string `json:"channel_label"`   // 更新通道中文标签
	// CurrentBuildAt 当前运行版本的构建日期（Unix 秒，0 表示未知）；开发通道按时间比较时展示
	CurrentBuildAt int64 `json:"current_build_at"`
	// LatestBuiltAt 发布方最后一次上传升级包的时间（Unix 秒，0 表示未知）；开发通道按时间比较时展示
	LatestBuiltAt int64 `json:"latest_built_at"`
	// TimeSource 开发通道的时间判据来源：asset（附件上传时间）/ release（Release 时间）
	TimeSource string `json:"time_source"`
	// LatestTag 最新版本的发布标签原文（含 v 前缀，如 v5.5.0；开发通道固定为 dev）
	LatestTag string `json:"latest_tag"`
	// LatestPublishedAt 该发布标签的发布时间（Unix 秒，0 表示未知）
	LatestPublishedAt int64 `json:"latest_published_at"`
}

// VersionSide 升级预览里「新旧版本对比」的一侧。
type VersionSide struct {
	Version string `json:"version"` // 版本号（开发通道为实际版本；稳定版为 tag 归一化；均不含 v 前缀）
	// Tag 发布标签（含 v 前缀）；当前侧为空表示本地构建没有对应发布标签
	Tag          string `json:"tag"`
	Channel      string `json:"channel"`       // 版本类型：stable / dev
	ChannelLabel string `json:"channel_label"` // 版本类型中文标签
	Prerelease   bool   `json:"prerelease"`    // 是否预发布
	Commit       string `json:"commit"`        // 构建提交哈希（未注入为空）
	// BuildAt 构建时间（Unix 秒，0 表示未知）：当前侧取构建期注入的构建日期，
	// 目标侧取发布方随附件发布的构建时间（开发通道才有）
	BuildAt int64 `json:"build_at"`
	// PublishedAt 该发布标签的发布时间（Unix 秒，0 表示未知）
	PublishedAt int64 `json:"published_at"`
	// Path 程序路径（目标侧为空：新版本尚未落盘）
	Path string `json:"path"`
	// BinarySize 裸二进制体积（字节，0 表示未知）
	BinarySize int64 `json:"binary_size"`
	// PackageSize 升级包（.tar.gz）体积（字节，0 表示未知）：只有目标侧能探测
	PackageSize int64 `json:"package_size"`
}

// DiskSpace 升级落盘目录所在分区的空间情况（预览用）。
type DiskSpace struct {
	Dir string `json:"dir"` // 落盘目录（程序所在目录）
	// Free 当前剩余空间（字节，0 表示取不到）
	Free int64 `json:"free"`
	// Required 本次升级至少需要（升级包体积 + 预留量；0 表示体积未知、无法估算）
	Required int64 `json:"required"`
	// Enough 是否满足；体积或剩余空间未知时按「不拦截」处理（与下载前检查口径一致）
	Enough bool `json:"enough"`
}

// PreviewResponse 升级预览（GET /upgrade/preview）。
//
// 一次请求给全「确认升级」所需的信息：检查结果、新旧版本对比、落盘分区空间。
// 与 /upgrade/check 的差别是它会额外探测升级包体积、读磁盘与程序文件——
// 因此只在用户真正打开升级弹窗时调用，自动检查路径不碰它。
type PreviewResponse struct {
	Info    Info        `json:"info"`    // 检查结果（与 /upgrade/check 同构）
	Current VersionSide `json:"current"` // 当前运行版本
	Target  VersionSide `json:"target"`  // 目标版本（无可升级版本时仅含已解析出的信息）
	Disk    DiskSpace   `json:"disk"`    // 落盘分区空间
	// CanUpgrade 是否可走在线升级（有新版本 + 二进制部署 + 有可用附件地址）
	CanUpgrade bool `json:"can_upgrade"`
}

// ChannelResponse 更新通道的查询/切换响应（GET、POST /upgrade/channel）。
type ChannelResponse struct {
	Channel string `json:"channel"` // 通道标识：stable（稳定版）/ dev（开发版）
	Label   string `json:"label"`   // 通道中文标签
}

// IgnoreResponse 版本忽略操作响应（POST /upgrade/ignore、/upgrade/unignore）。
type IgnoreResponse struct {
	Version string   `json:"version"` // 本次操作的版本号
	Ignored []string `json:"ignored"` // 操作后的忽略清单
}

// DownloadResponse 下载任务受理响应（POST /upgrade/download）。
type DownloadResponse struct {
	URL string `json:"url"` // 实际下载地址
}

// UploadResponse 升级包上传结果响应（POST /upgrade/upload）。
type UploadResponse struct {
	Path    string `json:"path"`    // 落盘路径（待替换文件）
	Size    int64  `json:"size"`    // 文件大小（字节）
	SHA256  string `json:"sha256"`  // 落盘裸二进制摘要
	Message string `json:"message"` // 面向用户的提示文案
	// Verified 本次是否比对过调用方提供的 SHA256SUMS：
	// false 表示只校验了包内二进制格式，前端应提示用户核对摘要
	Verified bool `json:"verified"`
}

// RestartResponse 重启面板响应（POST /upgrade/restart）。
type RestartResponse struct {
	Restart bool   `json:"restart"` // 重启
	Message string `json:"message"` // 消息
	// LoginURL 安全入口登录地址（`/<随机路径>/login`，相对站点根，前端以
	// `#` 拼接为 `origin#/...` 跳转；未启用安全入口时为空，回跳当前页）。
	// 重启后登录态可能失效，而入口路径刻意不向未登录请求暴露，
	// 因此趁重启响应（已鉴权的管理员请求）捎带给前端，用于自动跳转。
	LoginURL string `json:"login_url"`
}

// AboutInfo 「关于」信息。
type AboutInfo struct {
	Name    string `json:"name"`    // 名称
	Version string `json:"version"` // 版本号（开发版为 gvt 版本集合的实际版本；正式版为发布标签）
	// Channel 版本类型（构建期注入的更新通道）：dev（开发版）/ stable（正式版）
	Channel      string `json:"channel"`
	ChannelLabel string `json:"channel_label"` // 版本类型中文标签（开发版 / 稳定版）
	Commit       string `json:"commit"`        // 构建提交哈希（未注入为空）
	BuildDate    string `json:"build_date"`    // 构建日期（未注入为空）
	Package      string `json:"package"`       // 包
	GoVersion    string `json:"go_version"`    // Go版本
	OS           string `json:"os"`            // OS
	Arch         string `json:"arch"`          // Arch
	Author       string `json:"author"`        // 作者
	RepoURL      string `json:"repo_url"`      // 仓库URL
	ReleaseURL   string `json:"release_url"`   // 发布URL
	// UpgradeMethod binary / manual（部署形态为二进制宿主机安装）
	UpgradeMethod string `json:"upgrade_method"` // 更新方式
	TargetPath    string `json:"target_path"`    // 二进制模式下的程序路径
	Restartable   bool   `json:"restartable"`    // 是否会「替换二进制 + 自动重启」
}

// RollbackStatus 回滚可用性状态（GET /upgrade/rollback）。
type RollbackStatus struct {
	Available     bool   `json:"available"`       // 当前环境是否支持回滚（Linux 二进制形态）
	HasBackup     bool   `json:"has_backup"`      // 是否存在可回滚的备份
	BackupPath    string `json:"backup_path"`     // 备份文件路径
	BackupSize    int64  `json:"backup_size"`     // 备份大小（字节）
	BackupModTime int64  `json:"backup_mod_time"` // 备份时间（Unix 秒）
}

// LastCheckResponse GET /upgrade/last-check 响应：最近一次自动检查的缓存结果。
type LastCheckResponse struct {
	// Info 检查结果（从未执行过自动检查时为 null）
	Info *Info `json:"info"`
	// CheckedAt 最近一次自动检查时间（unix 秒；0 = 尚未执行）
	CheckedAt int64 `json:"checked_at"`
}
