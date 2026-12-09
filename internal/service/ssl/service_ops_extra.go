// service_ops_extra.go 证书服务辅助：入参清洗、引用计数、CA 过期判断。
package ssl

import (
	"strconv"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
)

// normalizeInput 清洗证书入参。
func normalizeInput(in *Input) {
	in.Name = strings.TrimSpace(in.Name)
	in.Remark = strings.TrimSpace(in.Remark)
	in.Source = strings.ToLower(strings.TrimSpace(in.Source))
	domains := make([]string, 0, len(in.Domains))
	for _, domain := range in.Domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if strings.Compare(domain, ``) != 0 {
			domains = append(domains, domain)
		}
	}
	if len(domains) == 0 && strings.Compare(in.Name, ``) != 0 {
		// 未填写域名时以名称作为域名（内网站点常用场景）
		domains = append(domains, strings.ToLower(in.Name))
	}
	in.Domains = domains
	if !certificatedata.ValidCertSource(in.Source) {
		in.Source = certificatedata.CertSourceInternal
	}
	if strings.Compare(in.AutoRenew, `on`) != 0 && strings.Compare(in.AutoRenew, `off`) != 0 {
		in.AutoRenew = `on`
	}
	in.KeyType = strconv.Itoa(ParseKeyType(in.KeyType))
}

// normalizeValidDays 把用户指定的年限转成天数：默认 1 年，范围 1~10 年
func normalizeValidDays(years int) int {
	if years <= 0 {
		return leafValidityDays
	}
	if years > 10 {
		years = 10
	}
	return years * 365
}

// boundCounts 统计各证书被站点引用的次数（数据访问下沉 repository/proxy）。
func boundCounts() (map[string]int, error) {
	return proxyRepo.CertReferenceCounts()
}

// CAExpired CA 是否已过期
func CAExpired() bool {
	ca, err := EnsureCA()
	if err != nil {
		return false
	}
	return time.Now().After(ca.cert.NotAfter)
}
