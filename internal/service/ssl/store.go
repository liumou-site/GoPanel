// store.go 证书私钥的持久化。
//
// 私钥不在数据表中明文存储，而是写入 data/ssl/keys/<id>.key（0600），
// 与证书元数据分离：
//   - 数据库导出/备份时不会带出私钥；
//   - 私钥文件权限限制为 0600，仅面板进程可读。
//
// 同时提供 WriteSiteFiles：把「证书 + 私钥」落成 Caddyfile 可引用的文件路径。
package ssl

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"
)

// keyDir 私钥目录（相对当前工作目录；测试可覆盖为临时目录）
var keyDir = filepath.Join(`data`, `ssl`, `keys`)

// KeyPath 私钥文件路径
func KeyPath(id uint) string {
	return filepath.Join(keyDir, strconv.FormatUint(uint64(id), 10)+`.key`)
}

// setCertificateKey 写入证书私钥（0600）
func setCertificateKey(m *certificatedata.Certificate, keyPEM string) {
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return
	}
	_ = writeFile(KeyPath(m.Id), []byte(keyPEM), 0o600)
}

// certificateKeyOf 读取证书私钥
func certificateKeyOf(m *certificatedata.Certificate) string {
	if m.Id == 0 {
		return ``
	}
	data, err := os.ReadFile(KeyPath(m.Id))
	if err != nil {
		return ``
	}
	return string(data)
}

// ensureKeyPair 确保证书与私钥文件都已就绪（私钥缺失时重新签发，避免站点渲染出无效配置）
func ensureKeyPair(m *certificatedata.Certificate) error {
	if m.CertPEM != `` && certificateKeyOf(m) != `` {
		return nil
	}
	if m.Source == certificatedata.CertSourceManual {
		return fmt.Errorf(`%w: 手工导入的证书缺少可用私钥，请重新导入`, ErrInvalidInput)
	}
	if m.Source == certificatedata.CertSourceACME {
		return fmt.Errorf(`%w: 云平台证书缺少可用私钥，请执行续期重新签发`, ErrInvalidInput)
	}
	if err := signInto(m, m.Serial, leafValidityDays); err != nil {
		return err
	}
	return nil
}

// SiteFiles 证书文件与私钥文件的绝对路径（供 Caddyfile 引用）
func SiteFiles(id uint) (certFile, keyFile string, err error) {
	m, err := loadByID(id)
	if err != nil {
		return ``, ``, err
	}
	if err := ensureKeyPair(m); err != nil {
		return ``, ``, err
	}
	if _, err := ensureCertFile(m); err != nil {
		return ``, ``, err
	}
	if _, err := ensureKeyFile(m); err != nil {
		return ``, ``, err
	}
	return CertPath(m.Id), KeyPath(m.Id), nil
}

// WriteSiteFiles 把证书与私钥写成文件并返回路径（幂等）
func WriteSiteFiles(id uint) (certFile, keyFile string, err error) {
	m, err := loadByID(id)
	if err != nil {
		return ``, ``, err
	}
	if err := ensureKeyPair(m); err != nil {
		return ``, ``, err
	}
	if err := os.MkdirAll(filepath.Dir(CertPath(m.Id)), 0o755); err != nil {
		return ``, ``, err
	}
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return ``, ``, err
	}
	if err := writeFile(CertPath(m.Id), []byte(m.CertPEM), 0o644); err != nil {
		return ``, ``, err
	}
	if err := writeFile(KeyPath(m.Id), []byte(certificateKeyOf(m)), 0o600); err != nil {
		return ``, ``, err
	}
	return CertPath(m.Id), KeyPath(m.Id), nil
}

// CertPath 证书文件路径（data/ssl/certs/<id>.crt）
func CertPath(id uint) string {
	return filepath.Join(`data/ssl/certs`, strconv.FormatUint(uint64(id), 10)+`.crt`)
}

// ensureCertFile 确保证书文件已写出
func ensureCertFile(m *certificatedata.Certificate) (string, error) {
	path := CertPath(m.Id)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return ``, err
	}
	if err := writeFile(path, []byte(m.CertPEM), 0o644); err != nil {
		return ``, err
	}
	return path, nil
}

// ensureKeyFile 确保私钥文件已写出
func ensureKeyFile(m *certificatedata.Certificate) (string, error) {
	path := KeyPath(m.Id)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return ``, err
	}
	key := certificateKeyOf(m)
	if err := writeFile(path, []byte(key), 0o600); err != nil {
		return ``, err
	}
	return path, nil
}
