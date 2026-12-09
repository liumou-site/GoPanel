package ssl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
)

// TestSetCertificateKeyDefersUntilUUID 证书创建时 UUID 由 GORM 回调生成，
// 签发阶段不能把私钥写到空前缀文件；拿到 UUID 后必须写到同名 key 文件。
func TestSetCertificateKeyDefersUntilUUID(t *testing.T) {
	oldDir := keyDir
	keyDir = t.TempDir()
	defer func() { keyDir = oldDir }()

	m := &certificatedata.Certificate{}
	setCertificateKey(m, `KEY-PEM`)
	if strings.Compare(m.KeyPEM, `KEY-PEM`) != 0 {
		t.Fatalf(`私钥应保留在内存, got %q`, m.KeyPEM)
	}
	if _, err := os.Stat(filepath.Join(keyDir, `.key`)); !os.IsNotExist(err) {
		t.Fatalf(`UUID 为空时不应写私钥文件: %v`, err)
	}

	m.Uuid = `01a24f68-d40c-7f2c-b4b3-72ede20bddf6`
	setCertificateKey(m, m.KeyPEM)
	data, err := os.ReadFile(KeyPath(m.Uuid))
	if err != nil {
		t.Fatalf(`读取私钥: %v`, err)
	}
	if strings.Compare(string(data), `KEY-PEM`) != 0 {
		t.Fatalf(`私钥内容不一致: %q`, data)
	}
}
