// privatekey_test.go 私钥管理的单元测试：名称校验、创建/列表/详情/删除闭环。
// 通过 resolveRoot 测试注入把目标用户 root 的 ~/.ssh 隔离到临时目录内，
// 不依赖真实系统用户环境。
package sshmanager

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sshdata "cnb.cool/liumou.site/GoPanel/internal/model/ssh"
)

// newTestService 构造以临时目录为 resolveRoot 的 Service，
// 并写入 etc/passwd 使 targetUser("root") 解析到临时目录内的 /root。
func newTestService(t *testing.T) *Service {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatalf("创建临时 etc 失败: %v", err)
	}
	passwd := "root:x:0:0:root:/root:/bin/bash\n"
	if err := os.WriteFile(filepath.Join(root, "etc", "passwd"), []byte(passwd), 0o644); err != nil {
		t.Fatalf("写入临时 passwd 失败: %v", err)
	}
	return &Service{resolveRoot: root, Timeout: defaultTimeout}
}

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

func TestPrivateKeyRoundTrip(t *testing.T) {
	// 用户名校验依赖系统用户表（/etc/passwd），仅 Linux 有意义
	if runtime.GOOS != `linux` {
		t.Skipf("依赖 Linux 系统用户，%s 平台跳过", runtime.GOOS)
	}

	s := newTestService(t)

	// 创建：自动命名 + 同步安装公钥
	item, gen, err := s.CreatePrivateKey(CreatePrivateKeyParams{User: `root`, Name: ``, Kind: sshdata.KeyTypeEd25519, Bits: 0, Comment: `panel-test`, InstallPub: true})
	if err != nil {
		t.Fatalf("创建私钥失败: %v", err)
	}
	if item.Name != `id_ed25519` {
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

	// 公钥已写入 authorized_keys
	authData, err := os.ReadFile(filepath.Join(s.resolveRoot, `root`, `.ssh`, `authorized_keys`))
	if err != nil || !strings.Contains(string(authData), `panel-test`) {
		t.Fatalf("公钥未写入 authorized_keys: %v", err)
	}

	// 列表：指纹与类型一致
	list, home, err := s.ListPrivateKeys(`root`)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if home != `/root` {
		t.Fatalf("home = %q, 期望 /root", home)
	}
	if len(list) != 1 || list[0].Fingerprint != gen.Fingerprint || list[0].Type != `ssh-ed25519` {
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
	if detail.Path != filepath.Join(`/root`, `.ssh`, item.Name) {
		t.Fatalf("详情路径 = %q", detail.Path)
	}
	if priv != gen.PrivateKey || !strings.Contains(pub, `panel-test`) {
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
	if runtime.GOOS != `linux` {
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
	if second.Name == first.Name {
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
	if runtime.GOOS != `linux` {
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
		if got := pubKeyComment(c.pub); got != c.want {
			t.Errorf(`pubKeyComment(%q) = %q, want %q`, c.pub, got, c.want)
		}
	}
}
