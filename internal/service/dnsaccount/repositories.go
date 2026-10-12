// 仓储单例：dnsaccount 包统一经此访问数据层。
package dnsaccount

import (
	dnsaccountrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/dnsaccount"
)

// dnsaccountRepo DNS 账号仓储。
var dnsaccountRepo = dnsaccountrepo.New()
