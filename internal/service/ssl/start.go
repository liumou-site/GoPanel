// start.go 证书自动续签调度的装配入口（应用启动时调用一次）。
package ssl

import (
	"cnb.cool/liumou.site/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou.site/GoPanel/internal/service/ssl/acme"
)

// StartRenewer 注册 DNS 账号凭据解析器并启动自动续签调度。
//
// ssl 包不直接依赖 dnsaccount 包（避免包循环），由本层负责桥接。
func StartRenewer() {
	RegisterDNSAccountResolver(func(uuid string) (*acme.Credentials, error) {
		cred, err := dnsaccount.NewService().Resolve(uuid)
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
	GlobalRenewer.Start()
}
