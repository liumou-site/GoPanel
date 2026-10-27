// routes_domain.go 证书与 DNS 域的装配及其全局桥接注入。
//
// 与 routes.go 分离的原因同 routes_agent.go：单文件有行数上限，而这里的每个
// 注册动作都夹着一段「为什么必须在这里桥接」的解释（包循环规避），
// 混在 registerRoutes 里会把「哪个域挂哪条链」这条主线彻底压掉。
package server

import (
	"github.com/gin-gonic/gin"

	certificatehandler "cnb.cool/liumou178/GoPanel/internal/handler/certificate"
	dnsaccountsvc "cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	proxysvc "cnb.cool/liumou178/GoPanel/internal/service/proxy"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	sslsvc "cnb.cool/liumou178/GoPanel/internal/service/ssl"
	sslacme "cnb.cool/liumou178/GoPanel/internal/service/ssl/acme"
)

// registerCertAndDNSServices 装配证书与 DNS 相关域：
// 证书续期 + 站点重载桥接、DNS 凭据校验/记录源桥接、连接状态定时检测。
func registerCertAndDNSServices(authed *gin.RouterGroup) {
	certificateH := certificatehandler.New(sslsvc.NewService())
	// 证书续期联动面板 HTTPS：面板 TLS 绑定的资产续期后自动重导（选择资产
	// 导入时记录绑定，见 service/settings/tls_assets.go；注入模式同上）
	sslsvc.RefreshPanelTLSCert = settingssvc.SyncTlsAssetIfBound
	certificateH.Register(authed.Group(`/certificate`))
	sslsvc.StartRenewer()
	// 证书续期成功后自动重载绑定站点：ssl 包反向依赖 proxy（proxy → webserver →
	// configsync → ssl）会形成包循环，此处桥接注入实现（与 DNS 凭据校验桥接同模式）
	sslsvc.ReloadSitesForCert = proxysvc.New().ReloadSitesByCert
	// DNS 账号「测试连接」：注入 acme 适配层的凭据校验实现（dnsaccount 包
	// 反向依赖 acme 会形成包循环，此处桥接）
	dnsaccountsvc.RegisterCredentialVerifier(sslacme.VerifyFromAccount)
	// DNS 解析记录（云平台源）：注入 acme 适配层的厂商记录列表器构建器（同上桥接模式）
	dnsaccountsvc.RegisterRecordSourceFactory(sslacme.NewRecordSource)
	// DNS 账号连接状态后台定时检测：复用同一凭据校验实现，
	// 开关与周期由「DNS 账号」页保存（KV system.dns_conn_check），默认关闭
	dnsaccountsvc.GlobalConnScheduler.Start()
}
