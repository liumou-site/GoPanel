// 仓储单例：ssl 包统一经此访问数据层。
package ssl

import (
	certificaterepo "cnb.cool/liumou178/GoPanel/internal/repository/certificate"
	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
)

// certificateRepo 证书仓储。
var certificateRepo = certificaterepo.New()

// proxyRepo 反向代理仓储（证书引用校验用）。
var proxyRepo = proxyrepo.New()
