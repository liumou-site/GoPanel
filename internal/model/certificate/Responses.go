// Responses.go SSL 证书域的读操作响应体（出参）。
package certificate

import "cnb.cool/liumou178/GoPanel/internal/model/enum"

// SSLCertView 证书视图（不含私钥；附带使用状态）。
type SSLCertView struct {
	Id          uint        `json:"id"`          // 主键ID
	Uuid        string      `json:"uuid"`        // 全局标识
	Name        string      `json:"name"`        // 名称
	Domains     []string    `json:"domains"`     // 覆盖域名（逗号分隔）
	Source      string      `json:"source"`      // 来源
	SourceName  string      `json:"source_name"` // 来源名称
	Issuer      string      `json:"issuer"`      // 签发者（CN）
	Serial      string      `json:"serial"`      // 序列号
	Fingerprint string      `json:"fingerprint"` // SHA-256 指纹
	NotBefore   uint        `json:"not_before"`  // 生效时间（Unix 秒）
	NotAfter    uint        `json:"not_after"`   // 到期时间（Unix 秒）
	KeyType     string      `json:"key_type"`    // 密钥类型
	AutoRenew   enum.Switch `json:"auto_renew"`  // 是否自动续期
	Remark      string      `json:"remark"`      // 备注
	Created     uint        `json:"created"`     // 创建时间（Unix 秒）
	Updated     uint        `json:"updated"`     // 更新时间（Unix 秒）
	Expired     bool        `json:"expired"`     // 过期时间（Unix 秒）
	ExpiresIn   int         `json:"expires_in"`  // 剩余天数，-1 表示未设置
	BoundCount  int         `json:"bound_count"` // 绑定的站点数量
	SelfSigned  bool        `json:"self_signed"` // 是否由面板私有 CA 签发
	// 云平台（ACME）签发相关信息
	CA             string `json:"ca"`               // ACME CA 标识
	CAName         string `json:"ca_name"`          // CA名称
	CAEndpoint     string `json:"ca_endpoint"`      // ACME 目录地址
	DNSAccountUuid string `json:"dns_account_uuid"` // DNS 账号UUID
	ACMEEmail      string `json:"acme_email"`       // ACME 账号邮箱
	LastRenewed    uint   `json:"last_renewed"`     // 最近续期时间（Unix 秒）
	LastError      string `json:"last_error"`       // 最近错误信息
	AutoRenewable  bool   `json:"auto_renewable"`   // 是否支持无人值守自动续签
	RenewNodeLabel string `json:"renew_node_label"` // 续签节点说明（如「到期前 7 天 / 3 天」）
}

// ListResult 证书列表响应（列表/下拉共用）。
type ListResult struct {
	List  []*SSLCertView `json:"list"`  // 列表
	Total int            `json:"total"` // 总计
}

// CAListResult ACME CA 列表响应。
type CAListResult struct {
	List  []*CA `json:"list"`  // 列表
	Total int   `json:"total"` // 总计
}

// RenewResult 证书续期响应。
type RenewResult struct {
	Renewed int    `json:"renewed"` // 本次实际触发续期的证书数量
	Label   string `json:"label"`   // 展示名
}
