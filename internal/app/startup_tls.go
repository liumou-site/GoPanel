// startup_tls.go HTTPS 直出的启动初始化：自建证书生成 + 热加载装配。
//
// [server] tls_enable 开启时面板端口直出 TLS：首次启动自动生成自建 CA 与
// 服务端证书（SAN 覆盖本机全部 IPv4 与主机名，见 internal/service/tlscert），
// 证书源（自建 / 后台切换的自定义证书）由 GetCertificate 按 mtime 缓存热加载，
// 切换无需重启。生成失败直接退出：配置要求 TLS 而降级明文是安全语义违约。
package app

import (
	"crypto/tls"
	"fmt"
	"os"
	"path/filepath"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	tlscert "cnb.cool/liumou178/GoPanel/internal/service/tlscert"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

// initPanelTLS HTTPS 初始化：返回 TLS 配置（未启用返回 nil）。
func initPanelTLS(cfg *config.Config) *tls.Config {
	if cfg == nil || !cfg.Server.TLSEnable {
		return nil
	}
	certDir := filepath.Join(util.PanelWorkDir(), `data`, `tls`)
	if err := tlscert.EnsureSelfSigned(certDir); err != nil {
		logger.Error(`HTTPS 证书初始化失败（data/tls 不可写或已损坏）`, zap.Error(err))
		os.Exit(1) //nolint:forbidigo // 启动期致命错误：配置要求 TLS，降级明文是安全违约
	}
	settingssvc.SetRuntimeTLS(true) // 设置页展示运行态（未启用时默认 false）
	logger.Info(`HTTPS 已启用（自建 CA 签发，证书源可在系统设置切换）`,
		zap.String(`ca_cert`, tlscert.CAPath(certDir)),
		zap.String(`dir`, certDir))
	_, _ = fmt.Fprintln(os.Stdout, `HTTPS 已启用：浏览器首次访问将提示不受信任，`+
		`可导入自建 CA 证书后消除（`+tlscert.CAPath(certDir)+`）`)
	return &tls.Config{
		GetCertificate: tlscert.NewLoader(certDir).GetCertificate,
		MinVersion:     tls.VersionTLS12,
	}
}
