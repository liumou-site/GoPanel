// service_ops_extra.go 证书服务辅助：入参清洗、引用计数、CA 过期判断。
package ssl

import (
	"strconv"
	"strings"
	"time"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"

	"cnb.cool/liumou.site/GoPanel/internal/store"
)

// normalizeInput 清洗证书入参。
func normalizeInput(in *Input) {
	in.Name = strings.TrimSpace(in.Name)
	in.Remark = strings.TrimSpace(in.Remark)
	in.Source = strings.ToLower(strings.TrimSpace(in.Source))
	domains := make([]string, 0, len(in.Domains))
	for _, domain := range in.Domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain != `` {
			domains = append(domains, domain)
		}
	}
	if len(domains) == 0 && in.Name != `` {
		// 未填写域名时以名称作为域名（内网站点常用场景）
		domains = append(domains, strings.ToLower(in.Name))
	}
	in.Domains = domains
	if !certificatedata.ValidCertSource(in.Source) {
		in.Source = certificatedata.CertSourceInternal
	}
	if in.AutoRenew != `on` && in.AutoRenew != `off` {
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

// boundCounts 统计各证书被站点引用的次数
func boundCounts() (map[uint]int, error) {
	db, err := store.GetDB()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		CertId uint // 证书 ID
		Total  int  // 被引用次数
	}
	err = db.Model(&proxydata.ReverseProxy{}).
		Select(`ssl_cert_id AS cert_id, COUNT(*) AS total`).
		Where(`ssl_cert_id > 0`).
		Group(`ssl_cert_id`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[uint]int, len(rows))
	for _, row := range rows {
		counts[row.CertId] = row.Total
	}
	return counts, nil
}

// CAExpired CA 是否已过期
func CAExpired() bool {
	ca, err := EnsureCA()
	if err != nil {
		return false
	}
	return time.Now().After(ca.cert.NotAfter)
}
