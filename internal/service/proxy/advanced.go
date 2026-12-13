// advanced.go 结构化高级配置的落库前校验与引擎相关 SSL 预检。
package proxy

import (
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webengine"
)

// validateAdvancedForTarget 按目标引擎校验结构化高级配置（能力适用性 + 参数 + 语义）。
// 与写盘预检不同，本校验在测试环境（diskApply=false）也执行：
// 高级配置是否合法只取决于引擎与站点字段，不依赖磁盘状态。
func validateAdvancedForTarget(m *proxydata.ReverseProxy, targetKey string) error {
	adv, err := webengine.Parse(m.AdvancedConfig)
	if err != nil {
		return err
	}
	ssl := m.SslEnabled.IsOn() || m.Protocol == proxydata.SiteProtocolHTTPS
	return webengine.Validate(adv, webengine.EngineFromTargetKey(targetKey), m.Type, ssl)
}

// checkSslCertRequired 启用 HTTPS 时必须选择证书，Caddy 可用自动签发代替。
//
// nginx / openresty 无法自动签发（ACME）也没有自签兜底；Caddy 虽然能走 tls
// internal 自签，但表单已把“证书”设为必选项、只允许自动签发作为替代，后端
// 按同一口径拦截，避免绕过表单写出浏览器不信任的自签站点。
func checkSslCertRequired(m *proxydata.ReverseProxy, targetKey string) error {
	ssl := m.SslEnabled.IsOn() || m.Protocol == proxydata.SiteProtocolHTTPS
	if !ssl || m.Type.IsTCP() {
		return nil
	}
	// Caddy 自动签发（ACME）已由 checkSslAuto 校验目标与域名，无需再引用证书。
	if m.SslAuto.IsOn() {
		return nil
	}
	if strings.TrimSpace(m.SslCertUuid) != `` {
		return nil
	}
	if webengine.EngineFromTargetKey(targetKey).IsNginx() {
		return berrors.New(berrors.CodeSiteSslCertRequired,
			`nginx / openresty 目标启用 HTTPS 需要选择面板托管证书（引擎无法自动签发或自签兜底）。`+
				`请在 SSL 配置中选择证书，或改用 Caddy 目标并开启自动签发`)
	}
	return berrors.New(berrors.CodeSiteSslCertRequired,
		`Caddy 目标启用 HTTPS 需要选择面板托管证书，或开启自动签发（ACME）。`)
}
