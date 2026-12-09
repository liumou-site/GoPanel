// privatekey_passphrase_test.go 私钥口令托管的单元测试：
// 创建 / 导入托管口令、详情读回、无口令语义与删除清理。
package sshmanager

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	"golang.org/x/crypto/ssh"
)

// withTestMasterKey 注入测试主密钥（口令加密依赖面板统一密钥体系）
func withTestMasterKey(t *testing.T) {
	t.Helper()
	t.Setenv(secret.EnvKey, "ssh-passphrase-vault-test-key")
}

// TestPrivateKeyPassphraseVault 口令托管闭环：创建带口令私钥后，
// 托管口令可在详情读回；删除私钥时侧车文件一并清理。
func TestPrivateKeyPassphraseVault(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}
	withTestMasterKey(t)
	s := newTestService(t)

	// 创建：口令加密落盘为侧车文件
	item, _, err := s.CreatePrivateKey(CreatePrivateKeyParams{
		User: `root`, Name: `vault-key`, Kind: sshdata.KeyTypeEd25519,
		Passphrase: `面板口令-pass123`,
	})
	if err != nil {
		t.Fatalf(`带口令创建失败: %v`, err)
	}
	sidecar := filepath.Join(s.resolveRoot, `root`, `.ssh`, item.Name+passFileSuffix)
	if data, err := os.ReadFile(sidecar); err != nil {
		t.Fatalf(`口令侧车文件未落盘: %v`, err)
	} else if strings.Contains(string(data), `面板口令-pass123`) {
		t.Fatal(`侧车文件不应保存口令明文`)
	}

	// 详情读回：明文一致
	pass, saved, err := s.GetPrivateKeyPassphrase(`root`, item.Name)
	if err != nil || !saved {
		t.Fatalf(`托管口令应可读回: pass=%q saved=%v err=%v`, pass, saved, err)
	}
	if strings.Compare(pass, `面板口令-pass123`) != 0 {
		t.Fatalf(`托管口令 = %q, 期望原口令`, pass)
	}

	// 删除私钥：侧车一并清理
	if err := s.DeletePrivateKey(`root`, item.Name); err != nil {
		t.Fatalf(`删除私钥失败: %v`, err)
	}
	if _, err := os.Lstat(sidecar); !os.IsNotExist(err) {
		t.Fatal(`删除私钥后口令侧车应被清理`)
	}
}

// TestPrivateKeyPassphraseImport 导入私钥时记录口令；未提供口令时不托管。
func TestPrivateKeyPassphraseImport(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}
	withTestMasterKey(t)
	s := newTestService(t)

	// 生成一把 OpenSSH 口令加密私钥作为导入素材
	gen, err := GenerateKeyPair(sshdata.KeyTypeEd25519, 0, ``, `src-pass`)
	if err != nil {
		t.Fatalf(`生成导入素材失败: %v`, err)
	}
	if _, err := ssh.ParseRawPrivateKeyWithPassphrase([]byte(gen.PrivateKey), []byte(`src-pass`)); err != nil {
		t.Fatalf(`导入素材应为口令加密私钥: %v`, err)
	}
	plain, err := GenerateKeyPair(sshdata.KeyTypeEd25519, 0, ``, ``)
	if err != nil {
		t.Fatalf(`生成未加密素材失败: %v`, err)
	}

	// 导入带口令私钥并记录口令
	item, _, err := s.ImportPrivateKey(ImportPrivateKeyParams{
		User: `root`, Name: `imported-enc`, PrivateKey: gen.PrivateKey,
		Passphrase: `import-pass`,
	})
	if err != nil {
		t.Fatalf(`导入带口令私钥失败: %v`, err)
	}
	pass, saved, err := s.GetPrivateKeyPassphrase(`root`, item.Name)
	if err != nil || !saved || strings.Compare(pass, `import-pass`) != 0 {
		t.Fatalf(`导入口令应可读回: pass=%q saved=%v err=%v`, pass, saved, err)
	}

	// 导入未加密私钥且未提供口令：不托管
	item2, _, err := s.ImportPrivateKey(ImportPrivateKeyParams{
		User: `root`, Name: `imported-plain`, PrivateKey: plain.PrivateKey,
	})
	if err != nil {
		t.Fatalf(`导入未加密私钥失败: %v`, err)
	}
	if pass, saved, _ := s.GetPrivateKeyPassphrase(`root`, item2.Name); strings.Compare(pass, ``) != 0 || saved {
		t.Fatalf(`未加密私钥不应托管口令: pass=%q saved=%v`, pass, saved)
	}
}

// TestPrivateKeyPassphraseListSkipsSidecar 侧车文件不进入私钥列表。
func TestPrivateKeyPassphraseListSkipsSidecar(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}
	withTestMasterKey(t)
	s := newTestService(t)
	if _, _, err := s.CreatePrivateKey(CreatePrivateKeyParams{
		User: `root`, Name: `sidecar-key`, Kind: sshdata.KeyTypeEd25519,
		Passphrase: `p`,
	}); err != nil {
		t.Fatalf(`创建失败: %v`, err)
	}
	list, _, err := s.ListPrivateKeys(`root`)
	if err != nil {
		t.Fatalf(`列表失败: %v`, err)
	}
	if len(list) != 1 || strings.Compare(list[0].Name, `sidecar-key`) != 0 {
		t.Fatalf(`列表应只含私钥本身: %d 项`, len(list))
	}
}
