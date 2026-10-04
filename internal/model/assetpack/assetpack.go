// Package assetpack 资产包（JSON）领域模型：跨机 / 备份导入导出。
//
// 资产包以 UUID 为天然引用：导出直接序列化全部资产表；导入先校验被引用
// UUID 是否在包内或库内，再按 uuid 列做幂等 upsert。
package assetpack

import "encoding/json"

// 资产包格式标识与版本。
const (
	PackageKind    = `gopanel-asset-package` // 资产包类型标识
	PackageVersion = 1                       // 资产包格式版本
)

// 资产分区键（各资产表的稳定键名，等于表名）。
const (
	SectionDNSAccount       = `dns_account`
	SectionCertificate      = `ssl_certificate`
	SectionUpstreamNode     = `upstream_node`
	SectionUpstream         = `upstream`
	SectionUpstreamNodeBind = `upstream_node_bind`
	SectionReverseProxy     = `reverse_proxy`
	SectionProxyBind        = `proxy_upstream_bind`
	SectionHostGroup        = `ssh_host_group`
	SectionHost             = `ssh_host`
	SectionDatabase         = `db_database`
	SectionDatabaseUser     = `db_database_user`
	SectionDatabaseGrant    = `db_database_grant`
	SectionDatabaseMysql    = `db_database_mysql`
	SectionDatabasePg       = `db_database_postgresql`
	SectionDatabaseMongo    = `db_database_mongodb`
)

// Package 资产包导出 / 导入载体。
type Package struct {
	Kind       string                     `json:"kind"`        // 固定为 gopanel-asset-package
	Version    int                        `json:"version"`     // 格式版本
	ExportedAt int64                      `json:"exported_at"` // 导出时间（Unix 秒）
	Assets     map[string]json.RawMessage `json:"assets"`      // 分区：表名 → 资产记录 JSON 数组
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
	Ok       bool              `json:"ok"`       // 校验是否通过
	Sections []*SectionStat    `json:"sections"` // 各分区统计
	Issues   []ValidationIssue `json:"issues"`   // 引用缺失
}
