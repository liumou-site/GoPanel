// cert_reload.go 证书续期成功后绑定站点的自动重载。
//
// 续期只刷新库记录与私钥文件，站点配置里引用的证书文件（data/ssl/certs/<id>.crt）
// 要到站点重新渲染（ApplySite）才会更新——绑定站点不重载就会一直使用旧证书。
// 本文件把绑定该证书的启用站点逐站重新渲染落盘并重载服务，让新证书立即生效。
// 实现由 server 装配注入 ssl 续期钩子（ssl 包反向依赖本包会形成包循环）。
package proxy

import (
	"fmt"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"

	"go.uber.org/zap"
)

// ReloadSitesByCert 重新渲染并重载绑定指定证书的启用站点，返回已重载数与失败明细。
//
// 过滤规则：仅处理状态启用、已落盘目标且实际启用 SSL 的站点。停用站点配置文件
// 名带 .disabled，若被重新渲染会按原名写出而意外复活，必须跳过。
func (s *Service) ReloadSitesByCert(certUuid, certName string) (int, []string) {
	rows, err := s.repo.ListByCert(certUuid)
	if err != nil {
		return 0, []string{fmt.Sprintf(`读取绑定证书 %s 的站点失败: %v`, certName, err)}
	}
	reloaded := 0
	failures := make([]string, 0)
	for _, m := range rows {
		if m.Status != enum.Enabled || strings.Compare(m.DeployTarget, ``) == 0 {
			continue
		}
		if !m.SslEnabled.IsOn() && m.Protocol != proxydata.SiteProtocolHTTPS {
			continue
		}
		if _, err := websvcsrv.ApplySite(m, m.DeployTarget); err != nil {
			failures = append(failures, fmt.Sprintf(`站点 [%s] 应用配置失败: %v`, m.Name, err))
			logger.Warn(`证书续期后重载站点失败`,
				zap.String(`cert_uuid`, certUuid), zap.String(`proxy_uuid`, m.Uuid),
				zap.String(`name`, m.Name), zap.Error(err))
			continue
		}
		reloaded++
		logger.Info(`证书续期后站点已自动重载`,
			zap.String(`cert_uuid`, certUuid), zap.String(`cert`, certName),
			zap.String(`proxy_uuid`, m.Uuid), zap.String(`name`, m.Name))
	}
	return reloaded, failures
}
