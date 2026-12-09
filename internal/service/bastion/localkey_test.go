package bastion

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// writeLocalKey 在用户 ~/.ssh 下写入一对 ed25519 密钥（加密与否由 passphrase 决定）。
//
// 家目录与 localsshkey 服务同口径取 user.Current().HomeDir，避免 $HOME 与
// passwd 家目录不一致的环境里写、读落在不同目录。
func writeLocalKey(t *testing.T, name, passphrase string) {
	t.Helper()
	u, err := user.Current()
	if err != nil {
		t.Skipf("取当前用户失败: %v", err)
	}
	home := u.HomeDir
	dir := filepath.Join(home, `.ssh`)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		// 精简容器 / 沙箱里 ~ 目录可能只读：这是环境限制，不是密钥功能缺陷。
		t.Skipf("当前环境不允许写入 ~/.ssh: %v", err)
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	var block *pem.Block
	if strings.Compare(passphrase, ``) == 0 {
		block, err = ssh.MarshalPrivateKey(priv, ``)
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, ``, []byte(passphrase))
	}
	if err != nil {
		t.Fatalf("序列化私钥失败: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		if os.IsPermission(err) {
			// 精简容器 / 沙箱里 ~ 目录可能只读：这是环境限制，不是密钥功能缺陷。
			t.Skipf("当前环境不允许写入 ~/.ssh: %v", err)
		}
		t.Fatalf("写入私钥失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
}

func TestResolveLocalKeyLoadsKey(t *testing.T) {
	writeLocalKey(t, `id_gopanel_test`, ``)
	in := &HostInput{AuthType: `key`, LocalKeyName: `id_gopanel_test`}
	if err := resolveLocalKey(in); err != nil {
		t.Fatalf("读取本机私钥失败: %v", err)
	}
	if strings.Compare(in.PrivateKey, ``) == 0 {
		t.Fatal("应把私钥内容填入 PrivateKey")
	}
	if _, err := ssh.ParsePrivateKey([]byte(in.PrivateKey)); err != nil {
		t.Fatalf("填入的私钥应可解析: %v", err)
	}
}

func TestResolveLocalKeyIgnoresEmptyName(t *testing.T) {
	in := &HostInput{AuthType: `key`}
	if err := resolveLocalKey(in); err != nil || strings.Compare(in.PrivateKey, ``) != 0 {
		t.Fatalf("未选本机私钥时应原样返回: %v %q", err, in.PrivateKey)
	}
}

func TestResolveLocalKeyEncryptedNeedsPassphrase(t *testing.T) {
	writeLocalKey(t, `id_gopanel_enc`, `secret-pass`)
	in := &HostInput{AuthType: `key`, LocalKeyName: `id_gopanel_enc`}
	if err := resolveLocalKey(in); !errors.Is(err, ErrCredentialMissing) {
		t.Fatalf("加密私钥缺口令应报凭据缺失，实际 %v", err)
	}
	// 补上口令后通过
	in.Passphrase = `secret-pass`
	if err := resolveLocalKey(in); err != nil {
		t.Fatalf("带口令应读取成功: %v", err)
	}
}

func TestResolveLocalKeyNotFound(t *testing.T) {
	in := &HostInput{AuthType: `key`, LocalKeyName: `id_not_exists_xyz`}
	if err := resolveLocalKey(in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("私钥不存在应返回参数错误，实际 %v", err)
	}
}

func TestLocalKeyUserFallback(t *testing.T) {
	if got := localKeyUser(&HostInput{Username: `deploy`}); strings.Compare(got, `deploy`) != 0 {
		t.Fatalf("默认应沿用主机登录用户，实际 %q", got)
	}
	if got := localKeyUser(&HostInput{Username: `deploy`, LocalKeyUser: `root`}); strings.Compare(got, `root`) != 0 {
		t.Fatalf("显式指定应优先，实际 %q", got)
	}
}

func TestLocalKeyList(t *testing.T) {
	if _, err := user.Current(); err != nil {
		t.Skip("无法获取当前用户")
	}
	writeLocalKey(t, `id_gopanel_test`, ``)
	res, err := LocalKeyList(``)
	if err != nil {
		t.Fatalf("列出本机私钥失败: %v", err)
	}
	if strings.Compare(res.SSHDir, ``) == 0 {
		t.Fatal("应返回 .ssh 目录路径")
	}
	found := false
	for _, k := range res.List {
		if strings.Compare(k.Name, `id_gopanel_test`) == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("列表中应包含刚写入的私钥: %+v", res.List)
	}
}

func TestResolveLocalKeyRejectsBadName(t *testing.T) {
	in := &HostInput{AuthType: `key`, LocalKeyName: `../etc/passwd`}
	if err := resolveLocalKey(in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法文件名应被拒绝，实际 %v", err)
	}
}
