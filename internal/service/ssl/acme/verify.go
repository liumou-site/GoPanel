// verify.go DNS 服务商凭据连通性校验。
//
// 供 DNS 账号「测试连接」使用：对厂商 API 发起一次只读探测，
// 不创建/删除任何记录；校验失败时返回带厂商原始错误描述的 error。
package acme

import (
	"context"
	"fmt"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/dnsaccount"
)

// verifier 支持连通性校验的 DNS 服务商适配器（各 provider_*.go 实现）
type verifier interface {
	verify(ctx context.Context) error
}

// VerifyCredentials 校验 DNS 服务商凭据连通性（只读探测，不产生任何变更）
func VerifyCredentials(ctx context.Context, cred *Credentials) error {
	p, err := NewProvider(cred)
	if err != nil {
		return err
	}
	v, ok := p.(verifier)
	if !ok {
		return nil
	}
	return v.verify(ctx)
}

// VerifyFromAccount 由托管 DNS 账号凭据校验连通性。
//
// dnsaccount 服务通过 RegisterCredentialVerifier 注入本函数（该包
// 反向依赖 acme 会形成包循环，由调用方桥接）。
func VerifyFromAccount(ctx context.Context, cred *dnsaccount.Credentials) error {
	if cred == nil {
		return fmt.Errorf(`%w: 缺少 DNS 账号凭据`, ErrProviderUnsupported)
	}
	return VerifyCredentials(ctx, &Credentials{
		Provider:     cred.Provider,
		AccessKey:    cred.AccessKey,
		AccessSecret: cred.AccessSecret,
		APIToken:     cred.APIToken,
		Region:       cred.Region,
	})
}
