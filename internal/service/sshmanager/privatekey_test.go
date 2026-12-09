// privatekey_test.go 私钥管理的单元测试：名称校验、创建/列表/详情/删除闭环。
// 通过 resolveRoot 测试注入把目标用户 root 的 ~/.ssh 隔离到临时目录内，
// 不依赖真实系统用户环境。
package sshmanager

import (
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"golang.org/x/crypto/ssh"
)

func TestValidPrivateKeyName(t *testing.T) {
	valid := []string{`id_ed25519`, `id_rsa`, `my-key_1`, `a.b`, `PanelKey`}
	for _, name := range valid {
		if !validPrivateKeyName(name) {
			t.Errorf("%q 应为合法私钥名", name)
		}
	}
	invalid := []string{
		``, `..`, `.hidden`, `x.pub`, `authorized_keys`, `authorized_keys2`,
		`known_hosts`, `config`, `has space`, `带中文`, `a/b`, strings.Repeat(`a`, 65),
	}
	for _, name := range invalid {
		if validPrivateKeyName(name) {
			t.Errorf("%q 应为非法私钥名", name)
		}
	}
}

func TestGenerateKeyPairUsesOpenSSHFormat(t *testing.T) {
	cases := []struct {
		kind sshdata.KeyType
		bits int
	}{
		{sshdata.KeyTypeEd25519, 0},
		{sshdata.KeyTypeRSA, 2048},
		{sshdata.KeyTypeECDSA, 256},
	}
	for _, c := range cases {
		gen, err := GenerateKeyPair(c.kind, c.bits, `panel-test`, ``)
		if err != nil {
			t.Fatalf("%s 生成失败: %v", c.kind, err)
		}
		block, _ := pem.Decode([]byte(gen.PrivateKey))
		if block == nil || strings.Compare(block.Type, `OPENSSH PRIVATE KEY`) != 0 {
			t.Fatalf("%s 未加密私钥应为 OpenSSH 格式，实际块类型 %v", c.kind, block)
		}
		if _, err := ssh.ParsePrivateKey([]byte(gen.PrivateKey)); err != nil {
			t.Fatalf("%s 私钥无法解析: %v", c.kind, err)
		}
	}
}

func TestPrivateKeyRoundTrip(t *testing.T) {
	// 用户名校验依赖系统用户表（/etc/passwd），仅 Linux 有意义
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}

	s := newTestService(t)

	// 创建：自动命名 + 同步安装公钥
	item, gen, err := s.CreatePrivateKey(CreatePrivateKeyParams{User: `root`, Name: ``, Kind: sshdata.KeyTypeEd25519, Bits: 0, Comment: `panel-test`, InstallPub: true})
	if err != nil {
		t.Fatalf("创建私钥失败: %v", err)
	}
	if strings.Compare(item.Name, `id_ed25519`) != 0 {
		t.Fatalf("自动命名 = %q, 期望 id_ed25519", item.Name)
	}
	if !strings.Contains(gen.PrivateKey, `PRIVATE KEY`) {
		t.Fatal("生成内容不是 PEM 私钥")
	}

	// 文件确实落盘（resolveRoot 重定向到临时目录）
	privPath := filepath.Join(s.resolveRoot, `root`, `.ssh`, item.Name)
	pubPath := privPath + `.pub`
	for _, p := range []string{privPath, pubPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("文件未落盘 %s: %v", p, err)
		}
	}
	privInfo, _ := os.Stat(privPath)
	if privInfo.Mode().Perm() != keyFileMode {
		t.Fatalf("私钥权限 = %v, 期望 0600", privInfo.Mode().Perm())
	}

	// 公钥已写入 authorized_keys，且与生成的私钥属于同一密钥对
	authData, err := os.ReadFile(filepath.Join(s.resolveRoot, `root`, `.ssh`, `authorized_keys`))
	if err != nil || !strings.Contains(string(authData), `panel-test`) {
		t.Fatalf("公钥未写入 authorized_keys: %v", err)
	}
	authPub, _, _, _, err := ssh.ParseAuthorizedKey(authData)
	if err != nil {
		t.Fatalf("authorized_keys 中的公钥无法解析: %v", err)
	}
	if got := ssh.FingerprintSHA256(authPub); strings.Compare(got, gen.Fingerprint) != 0 {
		t.Fatalf("authorized_keys 指纹 = %s, 期望 %s", got, gen.Fingerprint)
	}
	pubOnDisk, err := os.ReadFile(pubPath)
	if err != nil || strings.Compare(strings.TrimSpace(string(pubOnDisk)), gen.PublicKey) != 0 {
		t.Fatalf(".pub 公钥文件未随私钥生成或内容不一致: %v", err)
	}

	// 列表：指纹与类型一致
	list, home, err := s.ListPrivateKeys(`root`)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if strings.Compare(home, `/root`) != 0 {
		t.Fatalf("home = %q, 期望 /root", home)
	}
	if len(list) != 1 || strings.Compare(list[0].Fingerprint, gen.Fingerprint) != 0 || strings.Compare(list[0].Type, `ssh-ed25519`) != 0 {
		t.Fatalf("列表结果异常: %+v", list)
	}
	if !list[0].HasPub {
		t.Fatal("列表应标记存在同名 .pub")
	}

	// 详情：内容一致
	detail, priv, pub, err := s.GetPrivateKey(`root`, item.Name)
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	if strings.Compare(detail.Path, filepath.Join(`/root`, `.ssh`, item.Name)) != 0 {
		t.Fatalf("详情路径 = %q", detail.Path)
	}
	if strings.Compare(priv, gen.PrivateKey) != 0 || !strings.Contains(pub, `panel-test`) {
		t.Fatal("详情内容与创建结果不一致")
	}

	// 重名创建应被拒绝
	if _, _, err := s.CreatePrivateKey(CreatePrivateKeyParams{User: `root`, Name: item.Name, Kind: sshdata.KeyTypeEd25519, Bits: 0, Comment: ``, InstallPub: false}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("重名创建应返回 ErrInvalidInput, got %v", err)
	}

	// 删除：私钥与公钥一并移除
	if err := s.DeletePrivateKey(`root`, item.Name); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := os.Stat(privPath); !os.IsNotExist(err) {
		t.Fatal("私钥文件应已删除")
	}
	if _, err := os.Stat(pubPath); !os.IsNotExist(err) {
		t.Fatal("公钥文件应已删除")
	}
	if err := s.DeletePrivateKey(`root`, item.Name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复删除应返回 ErrNotFound, got %v", err)
	}
}

func TestPrivateKeyAutoNameConflict(t *testing.T) {
	// 用户名校验依赖系统用户表（/etc/passwd），仅 Linux 有意义
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}

	s := newTestService(t)
	first, _, err := s.CreatePrivateKey(CreatePrivateKeyParams{User: `root`, Name: ``, Kind: sshdata.KeyTypeEd25519, Bits: 0, Comment: ``, InstallPub: false})
	if err != nil {
		t.Fatalf("首次创建失败: %v", err)
	}
	second, _, err := s.CreatePrivateKey(CreatePrivateKeyParams{User: `root`, Name: ``, Kind: sshdata.KeyTypeEd25519, Bits: 0, Comment: ``, InstallPub: false})
	if err != nil {
		t.Fatalf("自动避开重名失败: %v", err)
	}
	if strings.Compare(second.Name, first.Name) == 0 {
		t.Fatalf("自动命名未避开已有名称: %q", second.Name)
	}
}

func TestPrivateKeyRejectsNonKeyAndUnsafeNames(t *testing.T) {
	s := newTestService(t)

	// 非法名称
	for _, name := range []string{`../evil`, `authorized_keys`, `.ssh`, `x.pub`} {
		if _, _, err := s.CreatePrivateKey(CreatePrivateKeyParams{User: `root`, Name: name, Kind: sshdata.KeyTypeEd25519, Bits: 0, Comment: ``, InstallPub: false}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("名称 %q 应被拒绝, got %v", name, err)
		}
	}

	// 删除前校验目标确为私钥：伪造一个同名非私钥文件
	sshDir := filepath.Join(s.resolveRoot, `root`, `.ssh`)
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(sshDir, `not-a-key`)
	if err := os.WriteFile(fake, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePrivateKey(`root`, `not-a-key`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非私钥文件应拒绝删除, got %v", err)
	}
}

func TestPrivateKeyListSkipsForeignFiles(t *testing.T) {
	// 用户名校验依赖系统用户表（/etc/passwd），仅 Linux 有意义
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}

	s := newTestService(t)
	sshDir := filepath.Join(s.resolveRoot, `root`, `.ssh`)
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{`notes.txt`, `known_hosts`, `authorized_keys`, `sub.dir`} {
		if err := os.WriteFile(filepath.Join(sshDir, name), []byte("data\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list, _, err := s.ListPrivateKeys(`root`)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("非私钥文件不应出现在列表: %+v", list)
	}
}

// TestPubKeyComment 从公钥文本取备注字段：三段式取第三段起、可含空格；缺备注返回空
func TestPubKeyComment(t *testing.T) {
	cases := []struct {
		pub  string
		want string
	}{
		{`ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... root@panel`, `root@panel`},
		{`ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... GoPanel Terminal`, `GoPanel Terminal`},
		{`ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI...`, ``},
		{``, ``},
	}
	for _, c := range cases {
		if got := pubKeyComment(c.pub); strings.Compare(got, c.want) != 0 {
			t.Errorf(`pubKeyComment(%q) = %q, want %q`, c.pub, got, c.want)
		}
	}
}

// TestCreatePrivateKeyWithPassphrase 口令生成：私钥为 OpenSSH 加密格式，可用口令解出
func TestCreatePrivateKeyWithPassphrase(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}
	s := newTestService(t)
	item, gen, err := s.CreatePrivateKey(CreatePrivateKeyParams{
		User: `root`, Name: `enc-key`, Kind: sshdata.KeyTypeEd25519,
		Comment: `panel`, Passphrase: `secret123`,
	})
	if err != nil {
		t.Fatalf(`口令创建失败: %v`, err)
	}
	if !strings.Contains(gen.PrivateKey, `BEGIN OPENSSH PRIVATE KEY`) {
		t.Fatalf(`口令私钥应为 OpenSSH 格式: %s`, gen.PrivateKey[:60])
	}
	if _, _, _, err := s.GetPrivateKey(`root`, item.Name); err != nil {
		t.Fatalf(`读取私钥失败: %v`, err)
	}
	if !item.Encrypted {
		t.Fatal(`档案应标记为已加密`)
	}
	// 口令可解出原始私钥
	if _, err := ssh.ParseRawPrivateKeyWithPassphrase([]byte(gen.PrivateKey), []byte(`secret123`)); err != nil {
		t.Fatalf(`口令解密失败: %v`, err)
	}
}

// TestImportPrivateKeyDerivesPub 导入未加密私钥：自动派生公钥并写入 .pub
func TestImportPrivateKeyDerivesPub(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}
	s := newTestService(t)
	gen, err := GenerateKeyPair(sshdata.KeyTypeEd25519, 0, ``, ``)
	if err != nil {
		t.Fatalf(`生成失败: %v`, err)
	}
	item, imported, err := s.ImportPrivateKey(ImportPrivateKeyParams{
		User: `root`, Name: `imported-key`, PrivateKey: gen.PrivateKey, Comment: `from-panel`,
	})
	if err != nil {
		t.Fatalf(`导入失败: %v`, err)
	}
	if strings.Compare(item.Name, `imported-key`) != 0 || strings.Compare(imported.PublicKey, ``) == 0 || strings.Compare(imported.Fingerprint, ``) == 0 {
		t.Fatalf(`导入结果不完整: item=%+v key=%+v`, item, imported)
	}
	if !strings.Contains(imported.PublicKey, `from-panel`) {
		t.Fatalf(`派生公钥应带备注: %s`, imported.PublicKey)
	}
	pubOnDisk, err := os.ReadFile(filepath.Join(s.resolveRoot, `root`, `.ssh`, `imported-key.pub`))
	if err != nil || !strings.Contains(string(pubOnDisk), `ssh-ed25519`) {
		t.Fatalf(`.pub 未落盘或内容异常: %v`, err)
	}
}

// TestImportPrivateKeyEncrypted 带口令私钥导入：无法离线解析，原样保存（可附公钥）
func TestImportPrivateKeyEncrypted(t *testing.T) {
	if strings.Compare(runtime.GOOS, `linux`) != 0 {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}
	s := newTestService(t)
	gen, err := GenerateKeyPair(sshdata.KeyTypeEd25519, 0, ``, `pwd`)
	if err != nil {
		t.Fatalf(`生成失败: %v`, err)
	}
	item, _, err := s.ImportPrivateKey(ImportPrivateKeyParams{
		User: `root`, Name: `enc-import`, PrivateKey: gen.PrivateKey, PublicKey: gen.PublicKey,
	})
	if err != nil {
		t.Fatalf(`加密私钥导入失败: %v`, err)
	}
	if !item.Encrypted || !item.HasPub {
		t.Fatalf(`档案应已加密且含公钥: %+v`, item)
	}
}

// TestImportPrivateKeyInvalid 非法内容应拒绝
func TestImportPrivateKeyInvalid(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.ImportPrivateKey(ImportPrivateKeyParams{User: `root`, Name: `bad`, PrivateKey: `not a key`}); err == nil {
		t.Fatal(`非 PEM 内容应被拒绝`)
	}
	if _, _, err := s.ImportPrivateKey(ImportPrivateKeyParams{User: `root`, Name: `dup`, PrivateKey: `x`}); err == nil {
		t.Fatal(`空内容应被拒绝`)
	}
}
