// acme_result.go 签发结果的落库写回与失败记录。
//
// 两条通道（ACME / 云厂商）的结果形态不同，但落库要写的东西一样：
// 证书链、签发者、序列号、指纹、有效期，以及失败原因。
package ssl

import (
	"fmt"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// recordIssueFailure 记录续期失败原因（仅针对已落库的证书，新签失败不产生脏数据）
func (s *Service) recordIssueFailure(m *certificatedata.Certificate, cause error) {
	if strings.Compare(m.Uuid, ``) == 0 {
		return
	}
	m.LastError = cause.Error()
	if len(m.LastError) > 500 {
		m.LastError = m.LastError[:500]
	}
	if err := certificateRepo.Update(m); err != nil {
		logger.Warn(`记录证书续期失败原因失败`, zap.String(`uuid`, m.Uuid), zap.Error(err))
	}
}

// rejectNonDomainInputs 拒绝 IP（ACME 只签发 DNS 标识）
func rejectNonDomainInputs(domains []string) error {
	for _, domain := range domains {
		if len(parseIPs([]string{domain})) > 0 {
			return fmt.Errorf(`%w: %s`, ErrInvalidDomainsForACME, domain)
		}
	}
	return nil
}
