// tls_assets.go 证书资产接入面板 HTTPS：资产列表、按资产导出与续期联动。
//
// 「系统设置 → HTTPS」的自定义证书支持直接从证书管理（ssl_certificate）里
// 选择——面板域名证书通常已在资产列表里（ACME 自动签发 / 手工导入），
// 再手抄一遍 PEM 既繁琐又容易过期忘更。选择即导出（WriteSiteFiles 确保
// 证书与私钥文件就绪），并记录资产绑定：该证书续期成功后自动重导，
// 面板 HTTPS 跟着资产走，无需人工再切换。
//
// 依赖方向：settings → ssl（单向）。续期回写经 ssl 包的注入点
// （RefreshPanelTLSCert，同 ReloadSitesForCert 模式）由 server 装配，
// 避免 ssl 反向依赖 settings。
package settings

import (
	"fmt"
	"os"
	"strings"

	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl"
	tlscert "cnb.cool/liumou178/GoPanel/internal/service/tlscert"
)

// TlsAssetSummary 资产选择器的最小摘要（名称 / 域名 / 到期足够挑选）。
type TlsAssetSummary struct {
	Uuid     string   `json:"uuid"`      // 资产 UUID
	Name     string   `json:"name"`      // 资产名称
	Domains  []string `json:"domains"`   // 覆盖域名
	Source   string   `json:"source"`    // 来源（acme / manual / internal）
	NotAfter uint     `json:"not_after"` // 到期时间（Unix 秒）
}

// TlsAssets 列出可选择的证书资产（按到期时间倒序，快到期的排前便于关注）。
func TlsAssets() []TlsAssetSummary {
	rows, _, err := ssl.NewService().List(&certificatedata.QueryRequest{Page: 1, Size: 100})
	if err != nil || len(rows) == 0 {
		return []TlsAssetSummary{}
	}
	out := make([]TlsAssetSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, TlsAssetSummary{
			Uuid: row.Uuid, Name: row.Name, Domains: row.Domains,
			Source: row.Source, NotAfter: row.NotAfter,
		})
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].NotAfter < out[j-1].NotAfter; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ExportAssetToTls 按资产 UUID 导出面板 TLS 证书（选择资产时调用）：
// WriteSiteFiles 确保证书与私钥文件就绪（内部证书缺私钥会自动补签，
// 手工导入缺私钥则报错由用户重新导入），读出 PEM 后经配对校验落盘。
func ExportAssetToTls(assetUuid string) error {
	if strings.Compare(assetUuid, ``) == 0 {
		return fmt.Errorf(`缺少证书资产 UUID`)
	}
	certPath, keyPath, err := ssl.WriteSiteFiles(assetUuid)
	if err != nil {
		return err
	}
	certPEM, err := os.ReadFile(certPath) // #nosec G304 -- 面板自身证书路径（证书资产目录内固定文件）
	if err != nil {
		return err
	}
	keyPEM, err := os.ReadFile(keyPath) // #nosec G304 -- 面板自身私钥路径（证书资产目录内固定文件）
	if err != nil {
		return err
	}
	return tlscert.SaveCustomFromAsset(certDir(), string(certPEM), string(keyPEM), assetUuid)
}

// SyncTlsAssetIfBound 证书资产更新（续期 / 重签）后的联动：面板 TLS 当前
// 使用的自定义证书若正绑定该资产，自动重导保持同步；失败只告警——
// 面板 HTTPS 不因资产同步失败中断（旧证书仍有效，下次续期再试）。
// 经 ssl.RefreshPanelTLSCert 注入（server 装配，见 reload_hook.go 同模式）。
func SyncTlsAssetIfBound(certUuid string) {
	if strings.Compare(certUuid, ``) == 0 || strings.Compare(tlscert.ActiveSource(), tlscert.SourceCustom) != 0 {
		return
	}
	if strings.Compare(tlscert.BoundAsset(), certUuid) != 0 {
		return
	}
	if err := ExportAssetToTls(certUuid); err != nil {
		logger.Warn(`证书资产续期后同步面板 HTTPS 失败（旧证书继续生效）`,
			zap.String(`asset_uuid`, certUuid), zap.Error(err))
		return
	}
	logger.Info(`证书资产续期已同步到面板 HTTPS`, zap.String(`asset_uuid`, certUuid))
}
