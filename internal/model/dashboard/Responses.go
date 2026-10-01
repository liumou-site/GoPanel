// Package dashboard 首页仪表盘统计域。
//
// 首页按面板实际业务资源展示统计数据（反向代理、SSL 证书、上游组、
// 主机节点、堡垒机主机、DNS 账号、已安装应用），替代旧版的用户数/任务数。
package dashboard

// Summary 首页资源统计（对应 GET /dashboard/summary）。
type Summary struct {
	Proxies             int64 `json:"proxies"`              // 反向代理数量
	Certificates        int64 `json:"certificates"`         // SSL 证书数量
	ExpiredCertificates int64 `json:"expired_certificates"` // 已过期 SSL 证书数量
	Upstreams           int64 `json:"upstreams"`            // 上游组数量
	HostNodes           int64 `json:"host_nodes"`           // 主机节点数量
	SSHHosts            int64 `json:"ssh_hosts"`            // 堡垒机主机数量
	DNSAccounts         int64 `json:"dns_accounts"`         // DNS 账号数量
	InstalledApps       int64 `json:"installed_apps"`       // 已安装应用数量
}
