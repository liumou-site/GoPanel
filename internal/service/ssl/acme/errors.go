// errors.go 把 ACME / 网络错误翻译为可读提示。
//
// 面板用户多为运维人员，错误提示需要直接指向「该改哪里」，
// 而不是抛出 acme 库的原始 JSON。
package acme

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/mholt/acmez/v3/acme"
)

// translateACMAError 翻译签发过程中的错误
func translateACMAError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New(`签发超时：CA 目录或 DNS 服务响应过慢，请检查网络或改用国内/自建 ACME 网关`)
	}
	if errors.Is(err, context.Canceled) {
		return errors.New(`签发已取消`)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return errors.New(`无法连接 CA 目录或 DNS 服务：` + err.Error() +
			`（若为境外 CA，建议在证书上选择自定义 ACME 网关地址）`)
	}
	var problem *acme.Problem
	if errors.As(err, &problem) {
		return errors.New(`CA 拒绝签发：` + problem.Detail)
	}
	var dnsProblem *acme.Subproblem
	if errors.As(err, &dnsProblem) {
		return errors.New(`CA 验证失败：` + dnsProblem.Detail)
	}
	message := err.Error()
	switch {
	case strings.Contains(message, `no solver`), strings.Contains(message, `no available challenge`):
		return errors.New(`CA 要求验证方式与 DNS-01 不匹配，请检查 DNS 账号与域名是否一致`)
	case strings.Contains(message, `account status is not valid`):
		return errors.New(`ACME 账号状态异常，请删除 data/ssl/acme/accounts 下对应密钥后重试`)
	case strings.Contains(message, `urn:ietf:params:acme:error:dns`):
		return errors.New(`DNS 校验失败：请确认解析记录已托管在所配置的云平台账号下`)
	}
	return err
}
