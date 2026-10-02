// provider_dnspod.go DNSPod 适配器（双通道自动识别）。
//
// 凭据识别：
//   - AccessKey 为 AKID 开头 → 腾讯云 API 3.0（SecretId/SecretKey），
//     走官方 SDK tencentcloud-sdk-go（TC3 签名由 SDK 完成），
//     见 provider_dnspod_tencent.go；
//   - 否则视为 DNSPod 经典登录令牌（格式「ID,Token」），走 dnsapi.cn 接口，
//     见 provider_dnspod_legacy.go。
package acme

import (
	"context"
	"strings"
)

// dnspodProvider DNSPod 适配器
type dnspodProvider struct {
	cred *Credentials // DNS 账号凭据
}

// isTencentCloudCredential 腾讯云 SecretId 固定以 AKID 开头
func isTencentCloudCredential(cred *Credentials) bool {
	return strings.HasPrefix(strings.TrimSpace(cred.AccessKey), `AKID`)
}

// tencent 凭据为腾讯云 AK/SK 时构建 SDK 适配器（否则返回 nil, nil）
func (p *dnspodProvider) tencent() (*tencentDnspod, error) {
	if !isTencentCloudCredential(p.cred) {
		return nil, nil
	}
	return newTencentDnspod(p.cred)
}

// CreateTXT 新增 TXT 记录（按凭据类型分流）
func (p *dnspodProvider) CreateTXT(ctx context.Context, record Record) (string, error) {
	if tc, err := p.tencent(); err != nil {
		return ``, err
	} else if tc != nil {
		return tc.CreateTXT(ctx, record)
	}
	return p.legacyCreateTXT(ctx, record)
}

// DeleteTXT 删除 TXT 记录（按凭据类型分流）
func (p *dnspodProvider) DeleteTXT(ctx context.Context, record Record) error {
	if tc, err := p.tencent(); err != nil {
		return err
	} else if tc != nil {
		return tc.DeleteTXT(ctx, record)
	}
	return p.legacyDeleteTXT(ctx, record)
}

// verify 连通性校验（按凭据类型分流）
func (p *dnspodProvider) verify(ctx context.Context) error {
	if tc, err := p.tencent(); err != nil {
		return err
	} else if tc != nil {
		return tc.verify(ctx)
	}
	return p.legacyVerify(ctx)
}

// 确保实现 Provider 接口
var _ Provider = (*dnspodProvider)(nil)
