// Responses.go waf 域的响应结构。
package waf

import (
	"cnb.cool/liumou178/GoPanel/internal/model/proxy"
	"cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// WafStatus 引擎状态与运行概览（列表页卡片数据）。
type WafStatus struct {
	EngineInstalled bool               `json:"engine_installed"`  // coraza-nginx 模块是否已安装
	ModuleVersion   string             `json:"module_version"`    // 模块版本（未安装为空）
	ServerKind      string             `json:"server_kind"`       // 关联的 Web 服务类型（nginx / openresty / ""）
	RunMode         servicemgr.RunMode `json:"run_mode"`          // 生效形态 native / docker（未检测到为空）
	Container       string             `json:"container"`         // 容器名（docker 形态；native 为空）
	CrsInstalled    bool               `json:"crs_installed"`     // OWASP CRS 规则集是否已下载
	CrsVersion      string             `json:"crs_version"`       // CRS 版本（未安装为空）
	CustomRuleCount int                `json:"custom_rule_count"` // 自定义规则条数
	LogCount        int64              `json:"log_count"`         // 审计日志条目数（粗计）
}

// WafCustomRuleItem 自定义规则条目（列表展示）。
type WafCustomRuleItem struct {
	Id      uint   `json:"id"`      // 主键
	Name    string `json:"name"`    // 规则名称
	Rule    string `json:"rule"`    // 完整规则内容（编辑回显用）
	Enabled string `json:"enabled"` // 是否启用
	Remark  string `json:"remark"`  // 备注
	Updated uint   `json:"updated"` // 更新时间
	Preview string `json:"preview"` // 规则内容截断预览（前 80 字符）
}

// WafLogItem 审计日志条目（解析 coraza 审计日志）。
type WafLogItem struct {
	Id       string   `json:"id"`        // 事务唯一 ID
	Time     string   `json:"time"`      // 请求时间
	ClientIp string   `json:"client_ip"` // 客户端 IP
	Method   string   `json:"method"`    // 请求方法
	Uri      string   `json:"uri"`       // 请求路径
	Status   string   `json:"status"`    // 响应状态码
	Messages []string `json:"messages"`  // 命中的规则消息（msg）
	Action   string   `json:"action"`    // 处置动作（blocked / detected / passed）
}

// WafSiteItem 站点级 WAF 状态（站点列表 + 绑定开关）。
type WafSiteItem struct {
	SiteUuid   string         `json:"site_uuid"`   // 站点 uuid
	SiteName   string         `json:"site_name"`   // 站点名称
	SiteType   proxy.SiteType `json:"site_type"`   // 站点类型
	Domain     string         `json:"domain"`      // 域名
	ListenPort int            `json:"listen_port"` // 监听端口
	Enabled    string         `json:"enabled"`     // WAF 开关（未绑定=off）
	Mode       string         `json:"mode"`        // 模式（未绑定取全局）
}

// WafSettings 全局设置（含状态查询所需信息）。
type WafSettings struct {
	Enabled           string `json:"enabled"`             // 全局开关
	Mode              string `json:"mode"`                // 模式
	CrsEnabled        string `json:"crs_enabled"`         // CRS 开关
	AuditEnabled      string `json:"audit_enabled"`       // 审计开关
	RequestBodyAccess string `json:"request_body_access"` // 请求体检查
}
