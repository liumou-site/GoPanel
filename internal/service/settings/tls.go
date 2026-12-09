// Package settings 系统设置域：HTTPS 证书源管理（查看 / 切换）。
//
// 面板直出 HTTPS（[server] tls_enable）时的证书有两套：自建 CA 签发
// （默认，启动时自动生成）与自定义证书（粘贴 PEM 保存）。本文件提供
// 查询与切换：切换与覆盖文件均为热生效（加载器按 mtime 缓存重载），
// 开关本身在配置文件（tls_enable），改动需重启——接口返回的 enabled
// 即当前运行态，便于前端给出「如何开启」的指引。
package settings

import (
	"path/filepath"
	"strings"
	"sync/atomic"

	"cnb.cool/liumou178/GoPanel/internal/util"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	tlscert "cnb.cool/liumou178/GoPanel/internal/service/tlscert"
)

// tlsCertDir 证书目录解析（包级变量供单测注入临时目录）。
var tlsCertDir = func() string { return filepath.Join(util.PanelWorkDir(), `data`, `tls`) }

// certDir 证书目录（与启动初始化同一位置）。
func certDir() string { return tlsCertDir() }

// runtimeTLSEnabled 当前运行态是否 HTTPS（启动时注入，避免本包反向依赖配置装配）。
var runtimeTLSEnabled atomic.Bool

// SetRuntimeTLS 启动装配时注入运行态（app 层调用）。
func SetRuntimeTLS(enabled bool) { runtimeTLSEnabled.Store(enabled) }

// TlsStateResponse GET /manager/settings/tls 响应（data 段）。
type TlsStateResponse struct {
	Enabled bool          `json:"enabled"` // 面板端口是否 HTTPS（配置 tls_enable，运行态）
	Source  string        `json:"source"`  // 当前证书源 self / custom
	Self    *tlscert.Info `json:"self"`    // 自建证书摘要（缺失为 null）
	Custom  *tlscert.Info `json:"custom"`  // 自定义证书摘要（未上传为 null）
	Active  *tlscert.Info `json:"active"`  // 实际生效证书摘要
	// BoundAsset 自定义证书绑定的证书资产 UUID（手动粘贴导入为空）
	BoundAsset string `json:"bound_asset"`
	// Assets 可选择的证书资产列表（证书管理同步，供选择器）
	Assets []TlsAssetSummary `json:"assets"`
	Hint   string            `json:"hint"` // 附加说明（如何开启 / CA 信任指引）
}

// TlsSaveRequest POST /manager/settings/tls 请求。
//
// source=custom 二选一：AssetUuid 从证书资产列表选择（导出并绑定，续期自动
// 同步）；Cert/Key 手动粘贴 PEM（不绑定资产）。
type TlsSaveRequest struct {
	Source    string `json:"source" binding:"required"` // self / custom
	AssetUuid string `json:"asset_uuid"`                // 证书资产 UUID（选择资产时用）
	Cert      string `json:"cert"`                      // 自定义证书 PEM（粘贴时用）
	Key       string `json:"key"`                       // 自定义私钥 PEM（粘贴时用）
}

// TlsState 查询 HTTPS 证书状态。
func TlsState() *TlsStateResponse {
	dir := certDir()
	state := &TlsStateResponse{
		Enabled:    runtimeTLSEnabled.Load(),
		Source:     tlscert.ActiveSource(),
		Self:       tlscert.SummaryOf(tlscert.SelfCertPath(dir), tlscert.SourceSelf),
		Custom:     tlscert.SummaryOf(tlscert.CustomCertPath(dir), tlscert.SourceCustom),
		BoundAsset: tlscert.BoundAsset(),
		Assets:     TlsAssets(),
	}
	if strings.EqualFold(state.Source, tlscert.SourceCustom) && state.Custom != nil {
		state.Active = state.Custom
	} else {
		state.Active = state.Self
	}
	if !state.Enabled {
		state.Hint = `面板当前以 HTTP 运行：在配置文件 [server] 段设置 tls_enable = true 并重启即可启用 HTTPS`
	} else {
		state.Hint = `自建证书的首次访问告警可通过导入自建 CA 消除：` + tlscert.CAPath(dir)
	}
	return state
}

// TlsSave 切换证书源：custom 校验并保存 PEM（热生效）；self 直接切回。
func TlsSave(req *TlsSaveRequest) (*TlsStateResponse, error) {
	dir := certDir()
	switch req.Source {
	case tlscert.SourceCustom:
		if strings.Compare(req.AssetUuid, ``) != 0 {
			if err := ExportAssetToTls(req.AssetUuid); err != nil {
				return nil, err
			}
		} else {
			if strings.Compare(req.Cert, ``) == 0 || strings.Compare(req.Key, ``) == 0 {
				return nil, berrors.ErrInvalidInput
			}
			if err := tlscert.SaveCustom(dir, req.Cert, req.Key); err != nil {
				return nil, err
			}
			tlscert.ClearBoundAsset() // 粘贴导入不绑定资产
		}
	case tlscert.SourceSelf:
		if err := tlscert.UseSelf(); err != nil {
			return nil, err
		}
		tlscert.ClearBoundAsset()
	default:
		return nil, berrors.ErrInvalidInput
	}
	return TlsState(), nil
}
