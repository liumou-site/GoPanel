package localsshkey

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// writeKeyPair 在 dir 下生成一对未加密的 ed25519 密钥文件（name / name.pub）
func writeKeyPair(t *testing.T, dir, name, comment string) ssh.PublicKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		t.Fatalf("序列化私钥失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatalf("写入私钥失败: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("构造公钥失败: %v", err)
	}
	pubLine := string(ssh.MarshalAuthorizedKey(sshPub))
	if strings.Compare(comment, ``) != 0 {
		pubLine = pubLine[:len(pubLine)-1] + ` ` + comment + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, name+`.pub`), []byte(pubLine), 0o644); err != nil {
		t.Fatalf("写入公钥失败: %v", err)
	}
	return sshPub
}

// newTestService 构造把 /home 重定向到临时目录的服务
func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	sshDir := filepath.Join(root, `home`, `tester`, `.ssh`)
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	s := NewService()
	s.resolveRoot = root
	return s, sshDir
}

func TestListFiltersNonKeys(t *testing.T) {
	s, sshDir := newTestService(t)
	writeKeyPair(t, sshDir, `id_ed25519`, `me@test`)
	// 功能性文件与公钥文件不应出现在列表里
	for _, name := range []string{`authorized_keys`, `known_hosts`, `config`, `.hidden`} {
		if err := os.WriteFile(filepath.Join(sshDir, name), []byte(`ssh-ed25519 AAAA`), 0o600); err != nil {
			t.Fatalf("写入 %s 失败: %v", name, err)
		}
	}
	res, err := s.List(`tester`)
	if err != nil {
		t.Fatalf("列出失败: %v", err)
	}
	if !res.CanRead || res.Total != 1 || len(res.List) != 1 {
		t.Fatalf("应只识别出 1 个私钥，实际 %+v", res)
	}
	key := res.List[0]
	if strings.Compare(key.Name, `id_ed25519`) != 0 || !key.HasPub || key.Encrypted {
		t.Fatalf("私钥档案不符预期: %+v", key)
	}
	if strings.Compare(key.Type, ssh.KeyAlgoED25519) != 0 || strings.Compare(key.Fingerprint, ``) == 0 || strings.Compare(key.Comment, `me@test`) != 0 {
		t.Fatalf("算法/指纹/备注解析错误: %+v", key)
	}
	if want := filepath.Join(`/home`, `tester`, `.ssh`, `id_ed25519`); strings.Compare(key.Path, want) != 0 {
		t.Fatalf("路径应为目标环境绝对路径 %s，实际 %s", want, key.Path)
	}
}

func TestListMissingDir(t *testing.T) {
	s, _ := newTestService(t)
	res, err := s.List(`nobody`)
	if err != nil {
		t.Fatalf("目录不存在不应报错: %v", err)
	}
	if res.CanRead || res.Total != 0 || strings.Compare(res.Hint, ``) == 0 {
		t.Fatalf("应返回空列表并给出提示: %+v", res)
	}
}

func TestReadPrivateKey(t *testing.T) {
	s, sshDir := newTestService(t)
	pub := writeKeyPair(t, sshDir, `id_ed25519`, ``)
	detail, err := s.Read(`tester`, `id_ed25519`)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if strings.Compare(detail.PrivateKey, ``) == 0 || strings.Compare(detail.PublicKey, ``) == 0 {
		t.Fatal("应返回私钥与同名公钥内容")
	}
	signer, err := ssh.ParsePrivateKey([]byte(detail.PrivateKey))
	if err != nil {
		t.Fatalf("读出的私钥应可解析: %v", err)
	}
	if strings.Compare(signer.PublicKey().Type(), pub.Type()) != 0 {
		t.Fatal("读出的私钥与公钥算法不一致")
	}
}

func TestReadRejects(t *testing.T) {
	s, sshDir := newTestService(t)
	writeKeyPair(t, sshDir, `id_ed25519`, ``)
	cases := []struct {
		name string
		key  string
		want error
	}{
		{name: `不存在`, key: `id_missing`, want: ErrNotFound},
		{name: `非法名称`, key: `../etc/passwd`, want: ErrInvalidInput},
		{name: `保留字`, key: `authorized_keys`, want: ErrInvalidInput},
	}
	for _, c := range cases {
		if _, err := s.Read(`tester`, c.key); !errors.Is(err, c.want) {
			t.Fatalf("%s 应返回 %v，实际 %v", c.name, c.want, err)
		}
	}
}

func TestReadRejectsNonKeyFile(t *testing.T) {
	s, sshDir := newTestService(t)
	if err := os.WriteFile(filepath.Join(sshDir, `not_a_key`), []byte(`hello`), 0o600); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if _, err := s.Read(`tester`, `not_a_key`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("非私钥文件应视为不存在，实际 %v", err)
	}
}

func TestEncryptedKeyDetected(t *testing.T) {
	// 只有 PEM 头、内容无法解析的私钥：应识别为私钥且标记加密
	data := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n")
	if !looksLikePrivateKey(data) {
		t.Fatal("应识别为私钥文件")
	}
	if _, _, encrypted := describe(data, ``); !encrypted {
		t.Fatal("无法解析的私钥应按加密处理（不回显错误指纹）")
	}
}
