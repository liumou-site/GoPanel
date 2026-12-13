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

// checkSslCertRequired nginx 系目标启用 HTTPS 必须引用托管证书。
//
// nginx 无法自动签发（ACME）也没有自签兜底：未引用证书时渲染层只能输出
// 注释占位，`listen ... ssl` 缺证书必然 nginx -t 失败——与其写盘后回滚，
// 不如落库前给一句能执行的话。Caddy 有 tls internal 自签兜底，不拦。
func checkSslCertRequired(m *proxydata.ReverseProxy, targetKey string) error {
	ssl := m.SslEnabled.IsOn() || m.Protocol == proxydata.SiteProtocolHTTPS
	if !ssl || m.Type.IsTCP() {
		return nil
	}
	if !webengine.EngineFromTargetKey(targetKey).IsNginx() {
		return nil
	}
	if strings.TrimSpace(m.SslCertUuid) != `` {
		return nil
	}
	return berrors.New(berrors.CodeSiteSslCertRequired,
		`nginx / openresty 目标启用 HTTPS 需要引用面板托管证书（引擎无法自动签发或自签兜底）。`+
			`请在 SSL 配置中选择证书，或改用 Caddy 目标（支持自动签发 / 自签）`)
}
