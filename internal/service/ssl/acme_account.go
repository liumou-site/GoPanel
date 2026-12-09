// acme_account.go ACME 签发所依赖的 DNS 账号：注入点、解析与**可用性前置校验**。
//
// 从 acme_issue.go 拆出来有两层原因：
//   - 行数门禁（单文件 300 行）；
//   - 更重要的是「账号从哪来、能不能用」与「证书怎么签」是两件事，混在一个
//     文件里，前置校验迟早会被当成签发流程的边角料。
//
// 依赖方向：ssl 包通过 Register* 系列函数接收外部实现（避免 ssl ↔ dnsaccount
// 的包循环依赖），未装配时一律不判 —— 单测环境没有账号仓储，不能因此误拦。
package ssl

import (
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"

	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
	"cnb.cool/liumou178/GoPanel/internal/service/ssl/acme"
)

// dnsAccountResolver DNS 账号凭据解析（由 service 包注入，避免包循环依赖）
var dnsAccountResolver func(uuid string) (*acme.Credentials, error)

// dnsAccountLoader 托管账号加载（校验渠道配对时需要渠道与厂商字段）
var dnsAccountLoader func(uuid string) (*dnsaccountdata.Account, error)

// RegisterDNSAccountResolver 注入 DNS 账号凭据解析实现（应用启动时调用一次）
func RegisterDNSAccountResolver(fn func(uuid string) (*acme.Credentials, error)) {
	dnsAccountResolver = fn
}

// RegisterDNSAccountLoader 注入托管账号加载实现（应用启动时调用一次）
func RegisterDNSAccountLoader(fn func(uuid string) (*dnsaccountdata.Account, error)) {
	dnsAccountLoader = fn
}

// resolveDNSAccount 解析 DNS 账号凭据
func resolveDNSAccount(uuid string) (*acme.Credentials, error) {
	if dnsAccountResolver == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsAccountResolver(uuid)
}

// dnsManagedAccountResolver 托管账号凭据解析（返回解密后的完整凭据）
var dnsManagedAccountResolver func(uuid string) (*dnsaccount.Credentials, error)

// RegisterDNSManagedAccountResolver 注入托管账号凭据解析实现（应用启动时调用一次）
func RegisterDNSManagedAccountResolver(fn func(uuid string) (*dnsaccount.Credentials, error)) {
	dnsManagedAccountResolver = fn
}

// resolveManagedAccount 解析托管账号的解密凭据（云厂商通道调厂商接口用）
func resolveManagedAccount(uuid string) (*dnsaccount.Credentials, error) {
	if dnsManagedAccountResolver == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsManagedAccountResolver(uuid)
}

// loadDNSAccount 读取托管账号（前置校验用）
func loadDNSAccount(uuid string) (*dnsaccountdata.Account, error) {
	if dnsAccountLoader == nil {
		return nil, ErrDNSAccountRequired
	}
	return dnsAccountLoader(uuid)
}

// checkDNSAccount 校验 DNS 账号当前可用（存在 + 已启用）。
//
// 为什么要在签发前单独校验：ACME 签发是后台任务，DNS-01 要等 DNS 生效 ——
// 账号不存在或停用时，用户要等一整个任务跑完才看到「失败」，而这两件事在
// **发请求之前**就知道。分开成两个码是因为下一步动作不同：不存在 → 重新选；
// 停用 → 去 DNS 账号页启用。
//
// 账号加载器未装配（单测 / 未初始化）时不判，让既有的渠道配对校验兜底 ——
// 不因为「查不到」而误拦。
func checkDNSAccount(uuid string) error {
	if strings.Compare(uuid, ``) == 0 {
		return berrors.New(berrors.CodeCertDNSAccountRequired,
			`未选择云平台 DNS 账号。自动签发要用它做 DNS-01 验证，`+
				`请先在「DNS 账号」页添加账号，并在证书上选中它`)
	}
	if dnsAccountLoader == nil {
		return nil
	}
	account, err := dnsAccountLoader(uuid)
	if err != nil {
		return berrors.Wrap(berrors.CodeCertDNSAccountNotFound,
			`所选 DNS 账号不存在或已被删除，请刷新页面重新选择`, err)
	}
	if account == nil {
		return berrors.New(berrors.CodeCertDNSAccountNotFound,
			`所选 DNS 账号不存在或已被删除，请刷新页面重新选择`)
	}
	if strings.Compare(account.Enabled, `on`) != 0 {
		return berrors.New(berrors.CodeCertDNSAccountDisabled,
			fmt.Sprintf(`DNS 账号「%s」已停用，无法用于 DNS-01 验证。请到「DNS 账号」页启用后再签发`, account.Name))
	}
	return nil
}
