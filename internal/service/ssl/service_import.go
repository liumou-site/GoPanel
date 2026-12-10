// service_import.go 手工导入第三方/商业证书。
//
// 导入内容为粘贴（或前端读文件后粘贴）的 PEM 文本：
//   - 证书支持证书链（多段 CERTIFICATE），首段视为站点证书（叶子）；
//   - 私钥支持 PKCS8 / PKCS1 / EC 明文格式，加密私钥不予受理；
//   - 证书与私钥允许混在一个输入里粘贴，导入时自动拆分并校验二者匹配；
//   - 来源记为 manual，私钥沿用面板约定 0600 落盘、不进数据库。
package ssl

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	"cnb.cool/liumou178/GoPanel/internal/model/enum"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// ImportInput 手工导入入参
type ImportInput struct {
	Name    string // 证书名称（唯一，作为导出文件名）
	CertPEM string // 证书 PEM（可含中间证书链，允许混入私钥块）
	KeyPEM  string // 私钥 PEM（PKCS8 / PKCS1 / EC 明文，允许混入证书块）
	Remark  string // 备注
}

// Import 手工导入证书（私钥在拿到主键后 0600 落盘，不落库）
func (s *Service) Import(in *ImportInput) (*certificatedata.SSLCertView, error) {
	in.Name = strings.TrimSpace(in.Name)
	if strings.Compare(in.Name, ``) == 0 {
		return nil, ErrInvalidInput
	}
	certPEM, keyPEM, leaf, err := splitKeyPairPEM(in.CertPEM, in.KeyPEM)
	if err != nil {
		return nil, fmt.Errorf(`%w: %v`, ErrInvalidInput, err)
	}
	exists, err := certificateRepo.Count(&certificatedata.QueryRequest{Name: &in.Name})
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrConflict
	}
	m := &certificatedata.Certificate{
		Name:        in.Name,
		Source:      certificatedata.CertSourceManual,
		Domains:     certificatedata.NormalizeDomains(strings.Join(domainsOfCert(leaf), `,`)),
		Issuer:      leaf.Issuer.CommonName,
		Serial:      strings.ToLower(leaf.SerialNumber.Text(16)),
		Fingerprint: Fingerprint(leaf),
		NotBefore:   util.ToUint(leaf.NotBefore.Unix()),
		NotAfter:    util.ToUint(leaf.NotAfter.Unix()),
		KeyType:     keyTypeOfCert(leaf),
		CertPEM:     certPEM,
		// 手工证书无法由面板续期，自动续期固定关闭
		AutoRenew: enum.Off,
		Remark:    in.Remark,
	}
	if len(m.DomainList()) == 0 {
		return nil, fmt.Errorf(`%w: 证书未包含域名（SAN 与 CN 均为空）`, ErrInvalidInput)
	}
	if err := certificateRepo.Create(m); err != nil {
		return nil, err
	}
	setCertificateKey(m, keyPEM)
	logger.Info(`导入证书成功`,
		zap.String(`uuid`, m.Uuid), zap.String(`name`, m.Name),
		zap.String(`domains`, m.Domains), zap.String(`issuer`, m.Issuer))
	return s.Get(m.Uuid)
}

// splitKeyPairPEM 从粘贴文本中拆出证书链与私钥，并校验二者匹配。
//
// 返回规范化后的证书链 PEM（叶子在前）、私钥 PEM 与叶子证书。
func splitKeyPairPEM(certPEM, keyPEM string) (certOut, keyOut string, leaf *x509.Certificate, err error) {
	var (
		chain   [][]byte // 证书链 DER（按粘贴顺序）
		keyDER  []byte
		keyType string
	)
	rest := []byte(certPEM + "\n" + keyPEM)
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		switch block.Type {
		case `CERTIFICATE`:
			chain = append(chain, block.Bytes)
		case `PRIVATE KEY`, `RSA PRIVATE KEY`, `EC PRIVATE KEY`:
			if keyDER != nil {
				return ``, ``, nil, errors.New(`私钥多于一段，请只保留一个私钥`)
			}
			keyDER, keyType = block.Bytes, block.Type
		case `ENCRYPTED PRIVATE KEY`:
			return ``, ``, nil, errors.New(`不支持加密私钥，请先解密为明文 PEM`)
		default:
			if len(block.Headers) > 0 {
				if _, encrypted := block.Headers[`Proc-Type`]; encrypted {
					return ``, ``, nil, errors.New(`不支持加密私钥，请先解密为明文 PEM`)
				}
			}
		}
	}
	if len(chain) == 0 {
		return ``, ``, nil, errors.New(`未找到证书（PEM 中缺少 CERTIFICATE 段）`)
	}
	if keyDER == nil {
		return ``, ``, nil, errors.New(`未找到私钥（PEM 中缺少 PRIVATE KEY 段）`)
	}
	leaf, err = x509.ParseCertificate(chain[0])
	if err != nil {
		return ``, ``, nil, fmt.Errorf(`证书解析失败: %w`, err)
	}
	certOut, keyOut = encodePEMChain(chain), encodePEMBlock(keyType, keyDER)
	// 证书与私钥必须成对（公钥指纹一致），避免站点配置出不工作的证书
	if _, err := tls.X509KeyPair([]byte(certOut), []byte(keyOut)); err != nil {
		return ``, ``, nil, fmt.Errorf(`证书与私钥不匹配: %w`, err)
	}
	return certOut, keyOut, leaf, nil
}

// encodePEMChain 把证书链 DER 依序规范化为 PEM 文本
func encodePEMChain(chain [][]byte) string {
	var b strings.Builder
	for _, der := range chain {
		b.Write(pem.EncodeToMemory(&pem.Block{Type: `CERTIFICATE`, Bytes: der}))
	}
	return b.String()
}

// encodePEMBlock 按原类型规范化 PEM 块
func encodePEMBlock(blockType string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
}

// domainsOfCert 提取证书覆盖域名：DNS SAN + IP SAN，为空时回退 CN
func domainsOfCert(cert *x509.Certificate) []string {
	out := make([]string, 0, len(cert.DNSNames)+len(cert.IPAddresses)+1)
	out = append(out, cert.DNSNames...)
	for _, ip := range cert.IPAddresses {
		out = append(out, ip.String())
	}
	if len(out) == 0 && strings.Compare(cert.Subject.CommonName, ``) != 0 {
		out = append(out, cert.Subject.CommonName)
	}
	return out
}

// keyTypeOfCert 由证书公钥推导密钥类型展示值（RSA 为位数，EC 为曲线名）
func keyTypeOfCert(cert *x509.Certificate) string {
	switch pub := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		return strconv.Itoa(pub.N.BitLen())
	case *ecdsa.PublicKey:
		return pub.Curve.Params().Name
	case ed25519.PublicKey:
		return `Ed25519`
	default:
		return ``
	}
}
