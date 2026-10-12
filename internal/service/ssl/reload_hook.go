// reload_hook.go 证书续期成功后绑定站点的自动重载钩子。
//
// 云平台 / 私有 CA 证书续期只刷新库记录与私钥文件，磁盘上的证书文件
// （data/ssl/certs/<id>.crt）与 Web 服务配置要等站点重新渲染（ApplySite）才会
// 更新——绑定站点不重载就会一直使用旧证书。
//
// ssl 包不能直接依赖 proxy / webserver（webserver → configsync → ssl 形成包循环），
// 因此「把绑定该证书的启用站点重新渲染并重载」的实现由 server 装配时注入，
// 与 DNS 凭据校验桥接（RegisterCredentialVerifier）同一模式。
package ssl

import (
	certificatedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/certificate"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"go.uber.org/zap"
)

// ReloadSitesForCert 续期成功后重载绑定该证书的站点。
// 返回已重载站点数与失败明细；nil 表示未注入实现（测试环境 / 未装配），调用方静默跳过。
var ReloadSitesForCert func(certUuid, certName string) (reloaded int, failures []string)

// reloadBoundSites 调用续期重载钩子并记录日志，返回重载数与失败明细。
func (s *Service) reloadBoundSites(m *certificatedata.Certificate) (int, []string) {
	if ReloadSitesForCert == nil {
		return 0, nil
	}
	reloaded, failures := ReloadSitesForCert(m.Uuid, m.Name)
	if reloaded > 0 {
		logger.Info(`续期证书绑定站点已自动重载`,
			zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name), zap.Int(`reloaded`, reloaded))
	}
	for _, f := range failures {
		logger.Warn(`续期证书绑定站点重载失败`,
			zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name), zap.String(`detail`, f))
	}
	return reloaded, failures
}
