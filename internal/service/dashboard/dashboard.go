// Package dashboard 首页仪表盘统计服务。
//
// 统计面板实际业务资源数量（反向代理、SSL 证书、上游组、主机节点、
// 堡垒机主机、DNS 账号、已安装应用），供首页统计卡片展示。
package dashboard

import (
	dashboarddata "cnb.cool/liumou.site/GoPanel/internal/model/dashboard"

	"cnb.cool/liumou.site/GoPanel/internal/repository/certificate"
	"cnb.cool/liumou.site/GoPanel/internal/repository/dnsaccount"
	"cnb.cool/liumou.site/GoPanel/internal/repository/hostnode"
	"cnb.cool/liumou.site/GoPanel/internal/repository/proxy"
	"cnb.cool/liumou.site/GoPanel/internal/repository/sshhost"
	"cnb.cool/liumou.site/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou.site/GoPanel/internal/repository/upstream"
)

// Service 首页仪表盘统计服务。
type Service struct{}

// New 创建仪表盘统计服务。
func New() *Service { return &Service{} }

// Summary 统计首页各业务资源数量。
//
// 任一资源统计失败即整体返回错误，避免首页展示误导性数据。
func (s *Service) Summary() (*dashboarddata.Summary, error) {
	out := &dashboarddata.Summary{}
	var err error
	if out.Proxies, err = proxy.New().Count(nil); err != nil {
		return nil, err
	}
	if out.Certificates, err = certificate.New().Count(nil); err != nil {
		return nil, err
	}
	if out.ExpiredCertificates, err = certificate.New().CountExpired(); err != nil {
		return nil, err
	}
	if out.Upstreams, err = upstream.NewUpstream().Count(nil); err != nil {
		return nil, err
	}
	if out.HostNodes, err = hostnode.New().Count(nil); err != nil {
		return nil, err
	}
	if out.SSHHosts, err = sshhost.New().Count(nil); err != nil {
		return nil, err
	}
	if out.DNSAccounts, err = dnsaccount.New().Count(nil); err != nil {
		return nil, err
	}
	if out.InstalledApps, err = storeinstalled.New().Count(nil); err != nil {
		return nil, err
	}
	return out, nil
}
