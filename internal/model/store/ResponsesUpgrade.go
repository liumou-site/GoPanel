// ResponsesUpgrade.go 应用「一键更新预览」的出参模型。
//
// 为什么要预览：更新弹窗原来只写「→ 平台最新版本」，用户看不到将升到哪个 tag、
// 什么时候发布、发布说明是什么、是正式版还是预发布。预览接口把这些一次给全，
// 并且与后台更新任务使用同一个目标 tag（预览失败不影响直接更新）。
package store

// UpgradePreview 一次一键更新预览（只读，不改变任何状态）。
type UpgradePreview struct {
	Id    uint   `json:"id"`    // 安装记录 ID
	Ident string `json:"ident"` // 应用标识
	Type  string `json:"type"`  // 部署类型：docker / binary

	// CurrentVersion 当前实际版本：二进制应用声明 version_arg 时取探测值，
	// 否则取安装记录版本（探测结果不回写数据库）
	CurrentVersion string `json:"current_version"`
	// CurrentVersionSource 当前版本的来源：probe（探测）/ record（安装记录）
	CurrentVersionSource string `json:"current_version_source"`

	// UpdateMode 更新判定方式：image（Docker 按镜像摘要）/ tag（二进制按版本 tag）
	UpdateMode string `json:"update_mode"`
	// Docker 镜像更新信息：有更新的镜像引用与两侧摘要。
	// tag 模式（二进制）下这些字段为空。
	ImageRef           string `json:"image_ref"`
	CurrentImageDigest string `json:"current_image_digest"`
	TargetImageDigest  string `json:"target_image_digest"`

	// TargetTag 目标 tag 原文（如 v0.4.2 / 0.1.18，以平台为准；与更新任务一致），
	// 无可用版本时为空；Docker 镜像更新没有目标 tag
	TargetTag string `json:"target_tag"`
	// LatestVersion / IsLatest 平台最新版本与「当前已是最新」状态（供前端展示）
	LatestVersion string `json:"latest_version"`
	IsLatest      bool   `json:"is_latest"`
	// TargetChannel / TargetChannelLabel 目标版本通道（stable/prerelease/dev）
	// 与展示名（正式版 / 预发布 / 开发版）
	TargetChannel      string `json:"target_channel"`
	TargetChannelLabel string `json:"target_channel_label"`
	// TargetPrerelease 平台是否把该版本标记为预发布
	TargetPrerelease bool `json:"target_prerelease"`
	// TargetPublishedAt 该 tag 的发布时间（Unix 秒，0=未知）
	TargetPublishedAt int64 `json:"target_published_at"`
	// ReleaseNotes 该 tag 的发布说明正文（平台未提供时为空）
	ReleaseNotes string `json:"release_notes"`
	// ReleaseURL 平台发布页地址（前端「查看发布页」入口，可能为空）
	ReleaseURL string `json:"release_url"`

	// HasUpdate 是否存在可升级版本（与列表 upgradable 同口径）
	HasUpdate bool `json:"has_update"`
	// Warning 降级原因（发布信息取不到 / 镜像摘要无法检测），不阻断更新
	Warning string `json:"warning,omitempty"`
}
