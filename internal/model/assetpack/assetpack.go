// Package assetpack 导入导出（JSON 或其打包 ZIP）领域模型：跨机迁移 / 备份恢复。
//
// 包内以 UUID 为天然引用：导出直接序列化全部资产表；导入先校验被引用
// UUID 是否在包内或库内，再按 uuid 列做幂等 upsert。
//
// 导出范围收敛为两档（[Scope]）：
//   - 仅资产：只含资产记录，适合在一套已有面板之间搬运业务配置；
//   - 全量：资产记录 + SQLite 数据库快照，恢复时覆盖整库（面板配置以外的
//     运行期数据都在库里，因此「全量」等价于此前的整目录数据备份）。
package assetpack

import "encoding/json"

// 导入导出包格式标识与版本。
const (
	PackageKind    = "gopanel-asset-package" // 包类型标识
	PackageVersion = 2                       // 包格式版本（v1 为纯资产包，仍可导入）
)

// 导出范围。
const (
	ScopeAssets = "assets" // 仅资产：只导出 / 导入资产记录
	ScopeFull   = "full"   // 全量：资产记录 + 数据库快照
)

// 资产分区键（各资产表的稳定键名，等于表名）。
const (
	SectionDNSAccount       = `dns_account`
	SectionCertificate      = `ssl_certificate`
	SectionUpstreamNode     = `upstream_node`
	SectionUpstream         = `upstream`
	SectionUpstreamNodeBind = `upstream_node_bind`
	SectionReverseProxy     = `reverse_proxy`
	SectionHostGroup        = `ssh_host_group`
	SectionHost             = `ssh_host`
	SectionDatabase         = `db_database`
	SectionDatabaseUser     = `db_database_user`
	SectionDatabaseGrant    = `db_database_grant`
	SectionDatabaseMysql    = `db_database_mysql`
	SectionDatabasePg       = `db_database_postgresql`
	SectionDatabaseMongo    = `db_database_mongodb`
)

// Package 导入导出载体。
type Package struct {
	Kind       string                     `json:"kind"`               // 固定为 gopanel-asset-package
	Version    int                        `json:"version"`            // 格式版本
	Scope      string                     `json:"scope"`              // 导出范围：assets / full（空按 assets）
	ExportedAt int64                      `json:"exported_at"`        // 导出时间（Unix 秒）
	Assets     map[string]json.RawMessage `json:"assets"`             // 分区：表名 → 资产记录 JSON 数组
	Database   *DatabaseDump              `json:"database,omitempty"` // 全量时才有的数据库快照
}

// DatabaseDump 数据库快照（SQLite 整库副本）。
type DatabaseDump struct {
	Driver   string `json:"driver"`    // 驱动类型（仅 sqlite 支持快照）
	FileName string `json:"file_name"` // 快照在 ZIP 内的条目名
	Bytes    int64  `json:"bytes"`     // 快照大小
	TmpPath  string `json:"-"`         // 快照临时文件路径（服务端进程内使用，不序列化）
}

// ImportOptions 导入选项。
type ImportOptions struct {
	DryRun    bool `json:"dry_run" form:"dry_run"`     // 仅校验不落库
	Overwrite bool `json:"overwrite" form:"overwrite"` // uuid 冲突时更新（false=仅插入新记录）
}

// SectionStat 单个分区的导入导出统计。
type SectionStat struct {
	Key     string `json:"key"`     // 分区键（表名）
	Total   int    `json:"total"`   // 包内记录数
	Created int    `json:"created"` // 新增数
	Updated int    `json:"updated"` // 更新数
	Skipped int    `json:"skipped"` // 跳过数（不覆盖且已存在）
}

// ValidationIssue 引用校验问题。
type ValidationIssue struct {
	Section string `json:"section"` // 发现问题的分区
	Field   string `json:"field"`   // 引用字段
	Uuid    string `json:"uuid"`    // 缺失的被引用 UUID
}

// Report 导入 / 校验结果。
type Report struct {
	Ok         bool              `json:"ok"`          // 校验是否通过
	Scope      string            `json:"scope"`       // 包范围：assets / full
	Sections   []*SectionStat    `json:"sections"`    // 各分区统计
	Issues     []ValidationIssue `json:"issues"`      // 引用缺失
	Restarted  bool              `json:"restarted"`   // 是否已写入数据库快照（需重启面板生效）
	BackupPath string            `json:"backup_path"` // 覆盖前的库文件备份路径
	Warnings   []string          `json:"warnings"`    // 导入过程中的非致命提示
}
