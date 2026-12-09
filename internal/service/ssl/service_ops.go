// service_ops.go 证书服务写操作：签发 / 续期 / 更新 / 删除 / 密钥导出。
package ssl

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Issue 用面板私有 CA 签发新证书（私钥一并落库托管）。
func (s *Service) Issue(in *Input) (*certificatedata.SSLCertView, error) {
	normalizeInput(in)
	if strings.Compare(in.Name, ``) == 0 || len(in.Domains) == 0 {
		return nil, ErrInvalidInput
	}
	exists, err := certificateRepo.Count(&certificatedata.QueryRequest{Name: &in.Name})
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrConflict
	}
	m := &certificatedata.Certificate{
		Name:      in.Name,
		Domains:   strings.Join(in.Domains, `,`),
		Source:    certificatedata.CertSourceInternal,
		KeyType:   in.KeyType,
		AutoRenew: in.AutoRenew,
		Remark:    in.Remark,
	}
	// 私有 CA 签发同样支持「一键续期」，但只有云平台证书能无人值守自动续签：
	// AutoRenew 在此保持用户选择，调度器按 Source 过滤
	m.ApplyDefaults()
	if err := signInto(m, ``, normalizeValidDays(in.ExpireYears)); err != nil {
		return nil, err
	}
	if err := certificateRepo.Create(m); err != nil {
		return nil, err
	}
	// Create 后才拿到 UUID，此时把内存私钥落到 data/ssl/keys/<uuid>.key
	setCertificateKey(m, m.KeyPEM)
	logger.Info(`签发私有证书成功`,
		zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name),
		zap.String(`domains`, m.Domains), zap.String(`serial`, m.Serial))
	return s.Get(m.Uuid)
}

// Renew 续期：沿用原序列号重新签发，覆盖域名与有效期按当前配置刷新
func (s *Service) Renew(uuid string, domains []string) (*certificatedata.SSLCertView, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if strings.Compare(m.Source, certificatedata.CertSourceACME) == 0 {
		// 云平台证书走 ACME 续期（DNS-01）
		return s.RenewACME(context.Background(), m.Uuid, domains)
	}
	if strings.Compare(m.Source, certificatedata.CertSourceInternal) != 0 {
		return nil, fmt.Errorf(`%w: 手工导入的证书不支持面板续期`, ErrInvalidInput)
	}
	if len(domains) > 0 {
		m.Domains = certificatedata.NormalizeDomains(strings.Join(domains, `,`))
	}
	if err := signInto(m, m.Serial, leafValidityDays); err != nil {
		return nil, err
	}
	if err := certificateRepo.Update(m); err != nil {
		return nil, err
	}
	s.reloadBoundSites(m)
	refreshPanelTLS(m)
	logger.Info(`续期私有证书成功`,
		zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name), zap.Uint(`not_after`, m.NotAfter))
	return s.Get(m.Uuid)
}

// Update 更新证书元信息（名称、域名、备注、自动续期开关），可选重新签发
func (s *Service) Update(uuid string, in *Input) (*certificatedata.SSLCertView, error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	normalizeInput(in)
	if strings.Compare(in.Name, ``) == 0 {
		return nil, ErrInvalidInput
	}
	if strings.Compare(in.Name, m.Name) != 0 {
		exists, err := certificateRepo.Count(&certificatedata.QueryRequest{Name: &in.Name})
		if err != nil {
			return nil, err
		}
		if exists > 0 {
			return nil, ErrConflict
		}
	}
	m.Name = in.Name
	m.Remark = in.Remark
	if strings.Compare(in.AutoRenew, ``) != 0 {
		m.AutoRenew = in.AutoRenew
	}
	if strings.Compare(m.Source, certificatedata.CertSourceACME) == 0 {
		if strings.Compare(in.CA, ``) != 0 {
			m.CA = strings.ToLower(strings.TrimSpace(in.CA))
		}
		m.CAEndpoint = strings.TrimSpace(in.CAEndpoint)
		m.ACMEEmail = strings.TrimSpace(in.ACMEEmail)
		if strings.Compare(in.DNSAccountUuid, ``) != 0 {
			m.DNSAccountUuid = in.DNSAccountUuid
		}
	}
	changedDomains := false
	if len(in.Domains) > 0 {
		normalized := strings.Join(in.Domains, `,`)
		changedDomains = strings.Compare(normalized, m.Domains) != 0
		m.Domains = normalized
	}
	if strings.Compare(m.Source, certificatedata.CertSourceInternal) == 0 && changedDomains {
		// 私有 CA 证书：域名变更必须重新签发，否则 SAN 与配置不符
		if err := signInto(m, m.Serial, leafValidityDays); err != nil {
			return nil, err
		}
	}
	if err := certificateRepo.Update(m); err != nil {
		return nil, err
	}
	return s.Get(m.Uuid)
}

// Delete 删除证书（被站点引用时拒绝）
func (s *Service) Delete(uuid string) error {
	if _, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid}); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	used, err := proxyRepo.CountByCert(uuid)
	if err != nil {
		return err
	}
	if used > 0 {
		return ErrInUse
	}
	if err := certificateRepo.DeleteByUuid(uuid); err != nil {
		return err
	}
	logger.Info(`删除证书成功`, zap.String(`uuid`, uuid))
	return nil
}

// KeyPair 取证书的证书链与私钥 PEM（删除/更新前会重新签发，私钥按需从库读取）
func (s *Service) KeyPair(uuid string) (certPEM, keyPEM string, err error) {
	m, err := certificateRepo.GetBy(&certificatedata.QueryRequest{Uuid: uuid})
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			return ``, ``, ErrNotFound
		}
		return ``, ``, err
	}
	if err := ensureKeyPair(m); err != nil {
		return ``, ``, err
	}
	return m.CertPEM, certificateKeyOf(m), nil
}

// signInto 用私有 CA 签发证书并回填元数据（序列号为空时沿用传入值以支持续期）
func signInto(m *certificatedata.Certificate, serialHex string, validDays int) error {
	domains := m.DomainList()
	if len(domains) == 0 {
		return ErrInvalidInput
	}
	certPEM, keyPEM, cert, _, err := issueLeaf(domains, m.KeyType, serialHex, validDays)
	if err != nil {
		return err
	}
	m.CertPEM = string(certPEM)
	setCertificateKey(m, string(keyPEM))
	m.Source = certificatedata.CertSourceInternal
	m.Issuer = cert.Issuer.CommonName
	m.Serial = strings.ToLower(cert.SerialNumber.Text(16))
	m.Fingerprint = Fingerprint(cert)
	m.NotBefore = util.ToUint(cert.NotBefore.Unix())
	m.NotAfter = util.ToUint(cert.NotAfter.Unix())
	return nil
}

// Fingerprint 证书 SHA-256 指纹（冒号分隔的大写十六进制）
func Fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	encoded := strings.ToUpper(hex.EncodeToString(sum[:]))
	parts := make([]string, 0, len(encoded)/2)
	for i := 0; i+2 <= len(encoded); i += 2 {
		parts = append(parts, encoded[i:i+2])
	}
	return strings.Join(parts, `:`)
}

// normalizeInput 清洗入参
