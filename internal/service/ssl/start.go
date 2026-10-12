// start.go 证书云平台签发的依赖装配与自动续签调度（应用启动时调用一次）。
package ssl

import (
	dnsaccountdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/ssl/acme"
)

// StartRenewer 注册 DNS 账号解析器（含渠道校验所需的账号元信息）并启动自动续签调度。
//
// ssl 包不直接依赖 dnsaccount 包（避免包循环），由本层负责桥接。
func StartRenewer() {
	svc := dnsaccount.NewService()
	RegisterDNSAccountResolver(func(uuid string) (*acme.Credentials, error) {
		cred, err := svc.Resolve(uuid)
		if err != nil {
			return nil, err
		}
		return &acme.Credentials{
			Provider:     cred.Provider,
			AccessKey:    cred.AccessKey,
			AccessSecret: cred.AccessSecret,
			APIToken:     cred.APIToken,
			Region:       cred.Region,
		}, nil
	})
	// 云厂商通道需要完整凭据（AK/SK + 地域）去调厂商证书接口
	RegisterDNSManagedAccountResolver(svc.Resolve)
	// 渠道配对校验读的是账号上的 provider / cert_provider 字段，不涉及明文凭据
	RegisterDNSAccountLoader(func(uuid string) (*dnsaccountdata.Account, error) {
		return svc.LoadAccount(uuid)
	})
	GlobalRenewer.Start()
}
