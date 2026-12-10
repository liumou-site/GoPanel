// store.go 证书私钥的持久化。
//
// 私钥不在数据表中明文存储，而是写入 data/ssl/keys/<uuid>.key（0600），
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
	"strings"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	certificaterepo "cnb.cool/liumou178/GoPanel/internal/repository/certificate"
)

// keyDir 私钥目录（相对当前工作目录；测试可覆盖为临时目录）
var keyDir = filepath.Join(`data`, `ssl`, `keys`)

// KeyPath 私钥文件路径
func KeyPath(uuid string) string {
	return filepath.Join(keyDir, uuid+`.key`)
}

// setCertificateKey 写入证书私钥（0600）
func setCertificateKey(m *certificatedata.Certificate, keyPEM string) {
	// 签发瞬间 UUID 尚未生成（由 Create 的 GORM 回调赋值），先把私钥留在内存，
	// 落库后再按 UUID 写文件，避免私钥写到空文件名导致证书与私钥不配对。
	m.KeyPEM = keyPEM
	if strings.Compare(m.Uuid, ``) == 0 {
		return
	}
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return
	}
	_ = writeFile(KeyPath(m.Uuid), []byte(keyPEM), 0o600)
}

// certificateKeyOf 读取证书私钥
func certificateKeyOf(m *certificatedata.Certificate) string {
	if strings.Compare(m.KeyPEM, ``) != 0 {
		return m.KeyPEM
	}
	if strings.Compare(m.Uuid, ``) == 0 {
		return ``
	}
	data, err := os.ReadFile(KeyPath(m.Uuid))
	if err != nil {
		return ``
	}
	return string(data)
}

// ensureKeyPair 确保证书与私钥文件都已就绪（私钥缺失时重新签发，避免站点渲染出无效配置）
func ensureKeyPair(m *certificatedata.Certificate) error {
	if strings.Compare(m.CertPEM, ``) != 0 && strings.Compare(certificateKeyOf(m), ``) != 0 {
		return nil
	}
	if strings.Compare(m.Source, certificatedata.CertSourceManual) == 0 {
		return fmt.Errorf(`%w: 手工导入的证书缺少可用私钥，请重新导入`, ErrInvalidInput)
	}
	if strings.Compare(m.Source, certificatedata.CertSourceACME) == 0 {
		return fmt.Errorf(`%w: 云平台证书缺少可用私钥，请执行续期重新签发`, ErrInvalidInput)
	}
	if err := signInto(m, m.Serial, leafValidityDays); err != nil {
		return err
	}
	// 重新签发会同时换证书与私钥，必须立即入库；否则后续 WriteSiteFiles
	// 会用旧证书配新私钥，nginx 检查直接报 key values mismatch。
	if err := certificaterepo.New().Update(m); err != nil {
		return err
	}
	return nil
}

// SiteFiles 证书文件与私钥文件的绝对路径（供 Caddyfile 引用）
func SiteFiles(uuid string) (certFile, keyFile string, err error) {
	m, err := loadByUuid(uuid)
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
	return absPath(CertPath(m.Uuid)), absPath(KeyPath(m.Uuid)), nil
}

// WriteSiteFiles 把证书与私钥写成文件并返回路径（幂等）
func WriteSiteFiles(uuid string) (certFile, keyFile string, err error) {
	m, err := loadByUuid(uuid)
	if err != nil {
		return ``, ``, err
	}
	if err := ensureKeyPair(m); err != nil {
		return ``, ``, err
	}
	if err := os.MkdirAll(filepath.Dir(CertPath(m.Uuid)), 0o750); err != nil {
		return ``, ``, err
	}
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return ``, ``, err
	}
	if err := writeFile(CertPath(m.Uuid), []byte(m.CertPEM), 0o644); err != nil {
		return ``, ``, err
	}
	if err := writeFile(KeyPath(m.Uuid), []byte(certificateKeyOf(m)), 0o600); err != nil {
		return ``, ``, err
	}
	return absPath(CertPath(m.Uuid)), absPath(KeyPath(m.Uuid)), nil
}

// absPath 把相对工作目录的存储路径转为绝对路径（配置内引用必须为绝对路径，
// 否则 nginx 按 prefix、caddy 按进程 cwd 解析，容器/服务视角下必然找不到文件）。
func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// CertPath 证书文件路径（data/ssl/certs/<uuid>.crt）
func CertPath(uuid string) string {
	return filepath.Join(`data/ssl/certs`, uuid+`.crt`)
}

// ensureCertFile 确保证书文件已写出
func ensureCertFile(m *certificatedata.Certificate) (string, error) {
	path := CertPath(m.Uuid)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return ``, err
	}
	if err := writeFile(path, []byte(m.CertPEM), 0o644); err != nil {
		return ``, err
	}
	return path, nil
}

// ensureKeyFile 确保私钥文件已写出
func ensureKeyFile(m *certificatedata.Certificate) (string, error) {
	path := KeyPath(m.Uuid)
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
