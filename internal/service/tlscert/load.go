// load.go 证书加载、信息摘要与热加载器。
//
// Loader 供 http.Server.TLSConfig.GetCertificate 使用：按证书源（KV
// system.tls_source）解析到 self / custom 两套文件之一，按 mtime+size
// 缓存解析结果——后台切换证书源或覆盖文件后，下一次握手即用新证书，
// 无需重启服务。
package tlscert

import (
	"crypto"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/netaddr"
	"cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// KV 存放证书源的键（与其它 system.* 设置同库同类型）。
const (
	kvType         = `system`
	kvKeySource    = `system.tls_source`
	sourceCacheTTL = 5 * time.Second
)

// loadPair 加载并解析证书对（PEM）。
func loadPair(certPath, keyPath string) (*x509.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	return pair.Leaf, nil
}

// loadPairWithCert 加载证书对并返回解析后的证书与 CA 私钥（CA 场景）。
func loadPairWithCert(certPath, keyPath string) (*x509.Certificate, crypto.Signer, error) {
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, nil, err
	}
	if pair.Leaf == nil {
		return nil, nil, errors.New(`证书缺少叶子节点`)
	}
	key, ok := pair.PrivateKey.(*rsa.PrivateKey)
	if !ok {
		return nil, nil, errors.New(`私钥类型不支持（期望 RSA）`)
	}
	return pair.Leaf, key, nil
}

// ActiveSource 当前证书源（KV 未写或值非法时视为 self）。
func ActiveSource() string {
	value, ok, _ := kv.New().GetValue(kvType, kvKeySource)
	if ok && strings.EqualFold(value, SourceCustom) {
		return SourceCustom
	}
	return SourceSelf
}

// SetSource 记录证书源（后台切换证书时调用）。
func SetSource(source string) error {
	if strings.Compare(source, SourceSelf) != 0 && strings.Compare(source, SourceCustom) != 0 {
		return fmt.Errorf(`未知证书源: %s`, source)
	}
	return kv.New().SetValue(kvType, kvKeySource, source, `text`)
}

// Info 证书摘要（设置页展示）。
type Info struct {
	Source    string   `json:"source"`     // self / custom（调用方填）
	Subject   string   `json:"subject"`    // 主题 CN
	Issuer    string   `json:"issuer"`     // 签发者 CN
	SANs      []string `json:"sans"`       // 覆盖的 IP 与域名
	NotBefore int64    `json:"not_before"` // 生效（unix 秒）
	NotAfter  int64    `json:"not_after"`  // 过期（unix 秒）
}

// SummaryOf 解析证书文件生成摘要；文件缺失返回 nil（未配置）。
func SummaryOf(certPath, source string) *Info {
	pemBytes, err := os.ReadFile(certPath) // #nosec G304 -- 面板自身证书路径（certDir() 下固定文件名）
	if err != nil {
		return nil
	}
	cert, err := parsePEMCert(pemBytes)
	if err != nil {
		return nil
	}
	info := &Info{Source: source, Subject: cert.Subject.CommonName, Issuer: cert.Issuer.CommonName,
		NotBefore: cert.NotBefore.Unix(), NotAfter: cert.NotAfter.Unix(), SANs: []string{}}
	for _, ip := range cert.IPAddresses {
		info.SANs = append(info.SANs, ip.String())
	}
	info.SANs = append(info.SANs, cert.DNSNames...)
	return info
}

// parsePEMCert 从 PEM 字节解析首张证书。
func parsePEMCert(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block == nil || strings.Compare(block.Type, `CERTIFICATE`) != 0 {
		return nil, errors.New(`未找到 CERTIFICATE 块`)
	}
	return x509.ParseCertificate(block.Bytes)
}

// Loader 热加载器：源选择与文件解析均带缓存。
type Loader struct {
	dir string

	mu       sync.Mutex
	sourceAt time.Time
	source   string
	certs    map[string]*cachedCert // 路径 → 解析缓存
}

type cachedCert struct {
	pair  *tls.Certificate
	mtime time.Time
	size  int64
}

// NewLoader 创建热加载器（dir 为证书目录）。
func NewLoader(dir string) *Loader {
	return &Loader{dir: dir, certs: map[string]*cachedCert{}}
}

// GetCertificate tls.Config 回调：按源选证书，custom 不可用时回退 self。
func (l *Loader) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	source := l.cachedSource()
	if strings.EqualFold(source, SourceCustom) {
		if pair, err := l.pair(CustomCertPath(l.dir), customKeyPath(l.dir)); err == nil {
			return pair, nil
		}
		// 自定义证书失效（文件损坏 / 过期被换）：回退自建证书保证面板可达，
		// 管理员仍能登录修复；错误已由 pair 的解析结果丢弃，无额外副作用
		_ = hello
	}
	return l.pair(SelfCertPath(l.dir), selfKeyPath(l.dir))
}

// cachedSource 源选择缓存（KV 读取每握手一次太重，5 秒内沿用）。
func (l *Loader) cachedSource() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.sourceAt) > sourceCacheTTL {
		l.source = ActiveSource()
		l.sourceAt = time.Now()
	}
	return l.source
}

// pair 加载证书对（按 mtime+size 缓存，文件变化即重载）。
func (l *Loader) pair(certPath, keyPath string) (*tls.Certificate, error) {
	st, err := os.Stat(certPath)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	cached := l.certs[certPath]
	l.mu.Unlock()
	if cached != nil && cached.mtime.Equal(st.ModTime()) && cached.size == st.Size() {
		return cached.pair, nil
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.certs[certPath] = &cachedCert{pair: &pair, mtime: st.ModTime(), size: st.Size()}
	l.mu.Unlock()
	return &pair, nil
}

// SaveCustom 校验并保存自定义证书对（PEM 文本），成功后源切到 custom。
// 校验用 tls.X509KeyPair：私钥不匹配 / 格式错误当场报错，不把坏文件写盘。
func SaveCustom(dir, certPEM, keyPEM string) error {
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		return fmt.Errorf(`证书与私钥不匹配或格式错误: %w`, err)
	}
	if err := atomicWrite(filepath.Join(dir, customCertFile), 0o644, []byte(certPEM)); err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(dir, customKeyFile), 0o600, []byte(keyPEM)); err != nil {
		return err
	}
	return SetSource(SourceCustom)
}

// UseSelf 切回自建证书源。
func UseSelf() error { return SetSource(SourceSelf) }

// customKeyPath 自定义私钥路径。
func customKeyPath(dir string) string { return filepath.Join(dir, customKeyFile) }

// netaddrHosts 本机 IPv4（安装地址打印同口径）。
func netaddrHosts() []string { return netaddr.Hosts() }

// kvKeyAsset 面板 TLS 当前绑定的证书资产 UUID（从资产列表选择时记录；
// 续期后据此自动重导，粘贴的 PEM 不绑定资产）。
const kvKeyAsset = `system.tls_asset_uuid`

// BoundAsset 当前绑定的证书资产 UUID（未绑定返回空串）。
func BoundAsset() string {
	value, ok, _ := kv.New().GetValue(kvType, kvKeyAsset)
	if !ok {
		return ``
	}
	return value
}

// setBoundAsset 记录 / 清除资产绑定。
func setBoundAsset(uuid string) error {
	if strings.Compare(uuid, ``) == 0 {
		return kv.New().SetValue(kvType, kvKeyAsset, ``, `text`)
	}
	return kv.New().SetValue(kvType, kvKeyAsset, uuid, `text`)
}

// SaveCustomFromAsset 从证书资产（certPEM / keyPEM 已就绪）导出面板 TLS 证书：
// 校验配对后写 custom.* 并记录资产绑定（续期后按绑定自动重导）。
func SaveCustomFromAsset(dir, certPEM, keyPEM, assetUuid string) error {
	if err := SaveCustom(dir, certPEM, keyPEM); err != nil {
		return err
	}
	return setBoundAsset(assetUuid)
}

// ClearBoundAsset 切回自建证书 / 改为粘贴时清除资产绑定。
func ClearBoundAsset() { _ = setBoundAsset(``) }
