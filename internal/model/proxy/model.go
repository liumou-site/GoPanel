// model.go 反向代理域的落库实体、领域方法说明。
//
// 代理经 upstream_uuid 至多绑定一个上游（负载均衡组，与 nginx proxy_pass
// 单目标语义对齐；多后端由上游组内的节点绑定承载）；
// 站点可引用托管证书（ssl_cert_uuid）。
package proxy

import (
	"net"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
)

// ReverseProxy 网站（反向代理 / 静态网站 / 子网站 / TCP-UDP 代理）。
type ReverseProxy struct {
	Id           uint             `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                     // 主键ID
	Uuid         string           `gorm:"column:uuid;size:36;uniqueIndex" json:"uuid" xml:"uuid"`                      // 全局标识（UUIDv7）
	Name         string           `gorm:"column:name" json:"name" xml:"name"`                                          // 名称
	Type         SiteType         `gorm:"column:type;size:20" json:"type" xml:"type"`                                  // 网站类型
	ListenPort   int              `gorm:"column:listen_port" json:"listen_port" xml:"listen_port"`                     // 监听端口
	Domain       string           `gorm:"column:domain" json:"domain" xml:"domain"`                                    // 检测域名
	Path         string           `gorm:"column:path" json:"path" xml:"path"`                                          // 路径
	Protocol     SiteProtocol     `gorm:"column:protocol" json:"protocol" xml:"protocol"`                              // HTTP 协议：http / https
	LoadBalance  enum.LoadBalance `gorm:"column:load_balance" json:"load_balance" xml:"load_balance"`                  // 历史负载均衡字段（渲染时由上游组策略覆盖）
	UpstreamUuid string           `gorm:"column:upstream_uuid;size:36;index" json:"upstream_uuid" xml:"upstream_uuid"` // 绑定的上游组UUID（负载均衡组，空=未绑定，转发回退本机端口；多后端由组内节点承载）
	SslEnabled   enum.Switch      `gorm:"column:ssl_enabled" json:"ssl_enabled" xml:"ssl_enabled"`                     // 是否启用 SSL
	SslAuto      enum.Switch      `gorm:"column:ssl_auto;size:8;default:off" json:"ssl_auto" xml:"ssl_auto"`           // Caddy 自动签发公网证书（ACME；仅 Caddy 目标且需域名）
	SslCertUuid  string           `gorm:"column:ssl_cert_uuid;size:36;index" json:"ssl_cert_uuid" xml:"ssl_cert_uuid"` // 引用托管证书（ssl_certificate.uuid）；启用 SSL 时必选（Caddy 自动签发除外）
	SslCertName  string           `gorm:"-" json:"ssl_cert_name" xml:"ssl_cert_name"`                                  // 引用证书名称（列表/详情展示用，不落库）
	Status       enum.Status      `gorm:"column:status" json:"status" xml:"status"`                                    // 状态
	Remark       string           `gorm:"column:remark" json:"remark" xml:"remark"`                                    // 备注
	Created      uint             `gorm:"column:created" json:"created" xml:"created"`                                 // 创建时间（Unix 秒）
	Updated      uint             `gorm:"column:updated" json:"updated" xml:"updated"`                                 // 更新时间（Unix 秒）

	// ---- 静态网站（type=static）----
	SiteDir    string `gorm:"column:site_dir;size:255" json:"site_dir" xml:"site_dir"`          // 站点根目录（如 /www/wwwroot/example）
	IndexFiles string `gorm:"column:index_files;size:255" json:"index_files" xml:"index_files"` // 默认文档（逗号分隔，如 index.html,index.htm）

	// ---- TCP/UDP 代理（type=tcp_udp）----
	ProxyProtocol enum.L4 `gorm:"column:proxy_protocol;size:10" json:"proxy_protocol" xml:"proxy_protocol"` // 四层协议
	ProxyTarget   string  `gorm:"column:proxy_target;size:255" json:"proxy_target" xml:"proxy_target"`      // 转发目标 host:port（如 127.0.0.1:3306）

	// ---- 子网站（type=sub_site）----
	ParentUuid string `gorm:"column:parent_uuid;size:36;index" json:"parent_uuid" xml:"parent_uuid"` // 父站点 UUID（预留关联，当前按域名+路径渲染）

	// ---- 高级配置 ----
	ExtraConfig    string `gorm:"column:extra_config;type:text" json:"extra_config" xml:"extra_config"`          // 高级配置片段（专家模式）：逐行追加进站点块（nginx 系为 server/stream 块内指令，caddy 为站点块内指令），可用于缓存、限流、OpenResty Lua 等
	AdvancedConfig string `gorm:"column:advanced_config;type:text" json:"advanced_config" xml:"advanced_config"` // 结构化高级配置（JSON，能力键→参数，见 webengine 注册表）：按引擎能力渲染，渲染顺序在 ExtraConfig 之前

	// ---- 站点配置落盘（部署目标记录，Apply 动作写入）----
	ConfFile     string `gorm:"column:conf_file;size:500" json:"conf_file" xml:"conf_file"`             // 最近一次落盘的配置文件（宿主机绝对路径，空=未落盘）
	DeployTarget string `gorm:"column:deploy_target;size:100" json:"deploy_target" xml:"deploy_target"` // 落盘目标键（webserver Target.Key()，如 nginx@native / openresty@docker:openresty）

	// ---- 授权访问（HTTP Basic Auth）----
	AuthEnabled   enum.Switch `gorm:"column:auth_enabled;size:3" json:"auth_enabled" xml:"auth_enabled"` // 是否启用授权访问
	AuthRealm     string      `gorm:"column:auth_realm;size:64" json:"auth_realm" xml:"auth_realm"`      // 认证提示语（浏览器弹窗展示）
	AuthUsers     string      `gorm:"column:auth_users;type:text" json:"-" xml:"-"`                      // 授权用户列表（JSON 数组，密码为面板密钥加密的密文，不外发）
	AuthUserNames []string    `gorm:"-" json:"auth_user_names" xml:"auth_user_names"`                    // 授权用户名列表（详情/编辑回显用，不含密码）
}

// TableName 表名（webx-top/db collection）
func (ReverseProxy) TableName() string { return `reverse_proxy` }

// SiteType 网站类型。
type SiteType string

// 网站类型取值
const (
	// SiteTypeReverse 反向代理（新建未指定类型时的默认值，见 ApplyDefaults）
	SiteTypeReverse SiteType = `reverse`
	// SiteTypeStatic 静态网站（文件托管）
	SiteTypeStatic SiteType = `static`
	// SiteTypeSub 子网站（父域名下的子路径站点）
	SiteTypeSub SiteType = `sub_site`
	// SiteTypeTCP 四层代理（TCP/UDP）
	SiteTypeTCP SiteType = `tcp_udp`
)

// Valid 校验网站类型取值。
func (t SiteType) Valid() bool {
	switch t {
	case SiteTypeReverse, SiteTypeStatic, SiteTypeSub, SiteTypeTCP:
		return true
	default:
		return false
	}
}

// IsTCP 是否四层（TCP/UDP）代理。
func (t SiteType) IsTCP() bool { return t == SiteTypeTCP }

// SiteProtocol 站点 HTTP 协议。
type SiteProtocol string

// 协议取值
const (
	// SiteProtocolHTTP 明文 HTTP
	SiteProtocolHTTP SiteProtocol = `http`
	// SiteProtocolHTTPS TLS（SSL 开关开启，由证书或 Caddy 自动签发承载）
	SiteProtocolHTTPS SiteProtocol = `https`
)

// 负载均衡策略取值（与 enum 包同值，保留在 proxy 包便于渲染与测试引用）。
//
// 网站表单不再配置负载均衡，数据库字段仅作历史兼容；
// 渲染时以所绑定上游组的负载均衡策略为准。
const (
	// LoadBalanceRoundRobin 轮询（默认，不输出指令）
	LoadBalanceRoundRobin = enum.LoadBalanceRoundRobin
	// LoadBalanceIPHash 按客户端 IP 哈希保持会话
	LoadBalanceIPHash = enum.LoadBalanceIPHash
	// LoadBalanceLeastConn 最少连接数优先
	LoadBalanceLeastConn = enum.LoadBalanceLeastConn
	// LoadBalanceRandom 随机挑选（Caddy 支持；nginx 系按轮询渲染）
	LoadBalanceRandom = enum.LoadBalanceRandom
)

// ApplyDefaults 新建时的业务默认值规范化
func (m *ReverseProxy) ApplyDefaults() {
	NormalizeProxyPath(m)
	if len(m.Type) == 0 {
		m.Type = SiteTypeReverse
	}
	if len(m.Protocol) == 0 {
		m.Protocol = SiteProtocolHTTP
	}
	if len(m.LoadBalance) == 0 {
		m.LoadBalance = LoadBalanceRoundRobin
	}
	if len(m.SslEnabled) == 0 {
		m.SslEnabled = enum.Off
	}
	if len(m.SslAuto) == 0 {
		m.SslAuto = enum.Off
	}
	if len(m.Status) == 0 {
		m.Status = enum.Enabled
	}
	if m.Type.IsTCP() && len(m.ProxyProtocol) == 0 {
		m.ProxyProtocol = enum.TCP
	}
	if len(m.AuthEnabled) == 0 {
		m.AuthEnabled = enum.Off
	}
	if m.AuthEnabled.IsOn() && len(strings.TrimSpace(m.AuthRealm)) == 0 {
		m.AuthRealm = `Authorized`
	}
	m.AuthRealm = strings.TrimSpace(m.AuthRealm)
}

// PathPrefix 归一化后的路径前缀（补前导 /；根路径统一为 /）
func (m *ReverseProxy) PathPrefix() string {
	path := strings.TrimSpace(m.Path)
	if strings.Compare(path, ``) == 0 {
		return `/`
	}
	if !strings.HasPrefix(path, `/`) {
		path = `/` + path
	}
	return path
}

// DisplayDomain 域名展示/渲染用值。
//
// 统一了三种配置格式各自的回退规则（caddy1 用原始地址、caddy2 用端口、nginx 用 localhost）：
//   - 有域名：默认端口（80/443）直接输出域名，非默认端口输出 `域名:端口`，
//     否则「导出 → 再导入」会丢掉监听端口（导入端只能从站点地址里解析端口）；
//   - 无域名：回退为监听端口 `:port`；端口缺失时回退 localhost。
func (m *ReverseProxy) DisplayDomain() string {
	domain := StringsTrimSpace(m.Domain)
	if strings.Compare(domain, ``) != 0 {
		if m.ListenPort > 0 && !isDefaultListenPort(m.ListenPort) && !hasExplicitPort(domain) {
			return domain + `:` + strconv.Itoa(m.ListenPort)
		}
		return domain
	}
	if m.ListenPort > 0 {
		return `:` + strconv.Itoa(m.ListenPort)
	}
	return `localhost`
}

// DefaultListenPort 站点地址的默认监听端口（http/https）
func isDefaultListenPort(port int) bool { return port == 80 || port == 443 }

// hasExplicitPort 判断站点地址是否已显式带端口（含 IPv6 的 [::1]:8080 形式）
func hasExplicitPort(host string) bool {
	if strings.HasPrefix(host, `[`) {
		_, _, err := net.SplitHostPort(host)
		return err == nil
	}
	idx := strings.LastIndex(host, `:`)
	if idx < 0 {
		return false
	}
	_, err := strconv.Atoi(host[idx+1:])
	return err == nil
}

// DomainKey 域名唯一性判定键：小写化、去空白、多个域名（逗号/空格分隔）排序后归一。
// 用于「同域名 + 同端口 + 同路径」不可重复的冲突校验。
func (m *ReverseProxy) DomainKey() string {
	raw := strings.TrimSpace(m.Domain)
	if strings.Compare(raw, ``) == 0 {
		return `*`
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';'
	})
	seen := make(map[string]bool, len(fields))
	hosts := make([]string, 0, len(fields))
	for _, field := range fields {
		host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(field), `.`))
		if strings.Compare(host, ``) == 0 || seen[host] {
			continue
		}
		seen[host] = true
		hosts = append(hosts, host)
	}
	if len(hosts) == 0 {
		return `*`
	}
	sortStrings(hosts)
	return strings.Join(hosts, `,`)
}

// ProxyEndpointKey 代理的唯一端点键：域名 + 监听端口 + 路径
func (m *ReverseProxy) ProxyEndpointKey() string {
	return m.DomainKey() + `|` + strconv.Itoa(m.ListenPort) + `|` + m.PathPrefix()
}

// StringsTrimSpace 去除首尾空白
func StringsTrimSpace(v string) string { return strings.TrimSpace(v) }

// NormalizeProxyPath 归一化代理路径前缀
func NormalizeProxyPath(m *ReverseProxy) {
	m.Path = m.PathPrefix()
}

// sortStrings 插入排序（域名数量极少，避免为一个用例引入 sort 依赖不必要开销）
func sortStrings(items []string) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j] < items[j-1]; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}
