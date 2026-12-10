// service.go 证书服务：列表 / 详情 / 自签签发 / 续期 / 删除 / 私有 CA 导出。
//
// 证书与站点解耦：站点通过 ssl_cert_uuid 引用证书，删除证书前会检查引用，
// 被引用的证书不允许直接删除，避免站点渲染出「引用了不存在的证书」。
package ssl

import (
	"errors"
	"strconv"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	"cnb.cool/liumou178/GoPanel/internal/model/enum"
)

// 业务错误哨兵
var (
	// ErrNotFound 证书不存在
	ErrNotFound = errors.New(`证书不存在`)
	// ErrInvalidInput 入参不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrConflict 名称重复
	ErrConflict = errors.New(`证书名称已存在`)
	// ErrInUse 证书被站点引用，无法删除
	ErrInUse = errors.New(`证书已被反向代理站点引用`)
)

// Service 证书服务
type Service struct{}

// NewService 构建服务实例
func NewService() *Service { return &Service{} }

// Input 证书提交入参
type Input struct {
	Name           string      `json:"name"`             // 证书名称
	Domains        []string    `json:"domains"`          // 域名列表
	KeyType        string      `json:"key_type"`         // 密钥类型（RSA / ECDSA）
	Source         string      `json:"source"`           // 证书来源：手工导入 / 私有 CA / ACME
	AutoRenew      enum.Switch `json:"auto_renew"`       // 自动续签开关
	ExpireYears    int         `json:"expire_years"`     // 自签证书有效期（年）
	Remark         string      `json:"remark"`           // 备注
	CA             string      `json:"ca"`               // 使用的 CA 标识（如 zeroSSL / buypass）
	CAEndpoint     string      `json:"ca_endpoint"`      // CA API 端点
	DNSAccountUuid string      `json:"dns_account_uuid"` // DNS 解析账号 UUID（ACME 验证用）
	ACMEEmail      string      `json:"acme_email"`       // ACME 注册邮箱
}

// StatusView 证书概览
type StatusView struct {
	Total       int  `json:"total"`         // 证书总数
	Internal    int  `json:"internal"`      // 私有 CA 签发数量
	Manual      int  `json:"manual"`        // 手工导入数量
	Expired     int  `json:"expired"`       // 已过期数量
	Expiring    int  `json:"expiring"`      // 30 天内到期
	CAReady     bool `json:"ca_ready"`      // 私有 CA 是否就绪
	CANotAfter  uint `json:"ca_not_after"`  // CA 证书过期时间（Unix 秒）
	CANotBefore uint `json:"ca_not_before"` // CA 证书生效时间（Unix 秒）
	// ACME 自动签发与续签概况
	ACME           int           `json:"acme"`             // ACME 证书数量
	AutoRenewable  int           `json:"auto_renewable"`   // 可自动续签数量
	RenewFailed    int           `json:"renew_failed"`     // 最近续签失败数量
	RenewEnabled   bool          `json:"renew_enabled"`    // 自动续签是否启用
	RenewNodes     []int         `json:"renew_nodes"`      // 续签检查节点（天）
	RenewNodeLabel string        `json:"renew_node_label"` // 节点说明文案
	RenewInterval  int           `json:"renew_interval"`   // 续签检查间隔（小时）
	Nodes          []*NodeStatus `json:"nodes"`            // 各节点到期证书统计
}

// NodeStatus 单个续签节点的到期证书数量（前端展示「3 天 / 7 天」节点命中情况）
type NodeStatus struct {
	Days  int `json:"days"`  // 节点天数
	Total int `json:"total"` // 该节点下即将到期的证书数量
}

// NewView 由数据模型构建视图
func NewView(m *certificatedata.Certificate) *certificatedata.SSLCertView {
	if m == nil {
		return nil
	}
	return &certificatedata.SSLCertView{
		Id:             m.Id,
		Uuid:           m.Uuid,
		Name:           m.Name,
		Domains:        m.DomainList(),
		Source:         m.Source,
		SourceName:     SourceName(m.Source),
		Issuer:         m.Issuer,
		Serial:         m.Serial,
		Fingerprint:    m.Fingerprint,
		NotBefore:      m.NotBefore,
		NotAfter:       m.NotAfter,
		KeyType:        m.KeyType,
		AutoRenew:      m.AutoRenew,
		Remark:         m.Remark,
		Created:        m.Created,
		Updated:        m.Updated,
		Expired:        m.Expired(),
		ExpiresIn:      m.ExpiringIn(),
		SelfSigned:     strings.EqualFold(m.Source, certificatedata.CertSourceInternal),
		CA:             m.CA,
		CAName:         certificatedata.CAName(m.CA),
		CAEndpoint:     m.CAEndpoint,
		DNSAccountUuid: m.DNSAccountUuid,
		ACMEEmail:      m.ACMEEmail,
		LastRenewed:    m.LastRenewed,
		LastError:      m.LastError,
		AutoRenewable:  strings.EqualFold(m.Source, certificatedata.CertSourceACME) && m.AutoRenew.IsOn() && strings.Compare(m.DNSAccountUuid, ``) != 0,
		RenewNodeLabel: RenewNodeLabel(),
	}
}

// RenewNodeLabel 当前续签节点说明（供列表与详情展示）
func RenewNodeLabel() string {
	settings := RenewSettingsGet()
	nodes := settings.Nodes()
	label := ``
	for i, node := range nodes {
		if i > 0 {
			label += ` / `
		}
		label += strconv.Itoa(node) + ` 天`
	}
	if !settings.Enabled {
		return `自动续签已关闭（节点 ` + label + `）`
	}
	return `到期前 ` + label
}

// SourceName 证书来源展示名
func SourceName(source string) string {
	switch source {
	case certificatedata.CertSourceManual:
		return `手工导入`
	case certificatedata.CertSourceACME:
		return `云平台自动签发`
	default:
		return `面板私有 CA 签发`
	}
}
