// tag.go 应用版本 tag 快照（每日同步落库，安装向导直接读本地）。
//
// 为什么落库：Docker 应用的版本列表要么查镜像仓库（国内需经加速站点、单次
// 可能十几秒），要么查 GitHub / Gitee 的 Git tag（匿名限流）。安装向导是高频
// 入口，每次进去都请求远端既慢又容易撞限流，还经常因为网络抖动显示「取不到
// 版本」；改为每天同步一次存本地，界面直接读库，并展示最后一次同步时间。
//
// 存的是**全量** tag（不是按商店设置截断后的前 N 个）：管理员调整展示数量后
// 立即生效，不必等下一轮同步。失败只更新尝试时间与原因，保留上一次成功的
// tag 列表——上游一时不可达不该让用户看到空列表。
package store

// AppTag 一个应用的版本 tag 快照（按「仓库 + 标识 + 安装类型」唯一：双类型
// 应用的 docker / binary 版本来源不同，不能共用一份快照）。
type AppTag struct {
	Id        uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                        // 主键ID
	RepoKey   string `gorm:"column:repo_key;size:300;uniqueIndex:uk_app_tag" json:"repo_key" xml:"repo_key"` // 仓库源主键
	Ident     string `gorm:"column:ident;size:120;uniqueIndex:uk_app_tag" json:"ident" xml:"ident"`          // 应用唯一标识
	Type      string `gorm:"column:type;size:20;uniqueIndex:uk_app_tag" json:"type" xml:"type"`              // 安装类型：docker / binary（版本取数来源不同）
	SpecHash  string `gorm:"column:spec_hash;size:64" json:"spec_hash" xml:"spec_hash"`                      // 取数时的应用描述摘要（描述变更后快照自动失效）
	Platform  string `gorm:"column:platform;size:20" json:"platform" xml:"platform"`                         // 来源平台：github / gitee / cnb / registry
	Source    string `gorm:"column:source;size:20" json:"source" xml:"source"`                               // 取数来源：git（项目 tag）/ registry（镜像 tag）
	Tags      string `gorm:"column:tags;type:text" json:"-" xml:"-"`                                         // tag 列表（JSON 数组，全量，不对外输出）
	TagCount  int    `gorm:"column:tag_count" json:"tag_count" xml:"tag_count"`                              // tag 总数（列表展示用，避免解析 JSON）
	Warning   string `gorm:"column:warning;size:500" json:"warning" xml:"warning"`                           // 最近一次同步失败原因（成功时清空）
	SyncedAt  uint   `gorm:"column:synced_at" json:"synced_at" xml:"synced_at"`                              // 最近一次成功同步时间（Unix 秒，0=从未成功）
	AttemptAt uint   `gorm:"column:attempt_at" json:"attempt_at" xml:"attempt_at"`                           // 最近一次尝试时间（成功或失败，到期判断用）
	Created   uint   `gorm:"column:created" json:"-" xml:"-"`                                                // 创建时间（不对外输出）
	Updated   uint   `gorm:"column:updated" json:"-" xml:"-"`                                                // 修改时间（不对外输出）
}

// TableName 表名
func (AppTag) TableName() string { return `store_app_tag` }

// AppTagQueryRequest tag 快照查询条件（指针字段为非空才算条件）。
type AppTagQueryRequest struct {
	RepoKey *string // 仓库源主键
	Ident   *string // 应用唯一标识
	Type    *string // 安装类型
}
