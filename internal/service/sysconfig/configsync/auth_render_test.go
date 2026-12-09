// auth_render_test.go 站点授权访问渲染测试：nginx htpasswd 引用行与 caddy basic_auth 行。
package configsync

import (
	"crypto/sha1"
	"encoding/base64"
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	"cnb.cool/liumou178/GoPanel/internal/secret"

	"golang.org/x/crypto/bcrypt"
)

func TestAuthLinesRender(t *testing.T) {
	t.Setenv(secret.EnvKey, "gopanel-test-master-key-auth-0123456789abcdef")
	svc := &ConfigSyncService{}
	enc, err := secret.Encrypt("pw1", secret.ContextProxyAuthUser)
	if err != nil {
		t.Fatal(err)
	}
	m := &proxydata.ReverseProxy{
		Name:        "demo",
		Type:        "reverse",
		AuthEnabled: `on`,
		AuthRealm:   "Restricted",
	}
	m.AuthUsers, _ = proxydata.EncodeAuthUsers([]proxydata.SiteAuthUser{{Username: "u1", Password: enc}})

	// nginx 系：auth_basic + auth_basic_user_file（配置目录被测试接管）
	dir := t.TempDir()
	orig := configDirForOverride
	configDirForOverride = func(string) (string, error) { return dir, nil }
	t.Cleanup(func() { configDirForOverride = orig })

	lines := svc.renderNginxAuthLines("nginx", m, "\t")
	if !strings.Contains(lines, `auth_basic "Restricted";`) ||
		!strings.Contains(lines, `auth_basic_user_file `) ||
		!strings.Contains(lines, `gopanel_auth_demo.htpasswd`) {
		t.Fatalf("nginx 授权行异常: %q", lines)
	}

	// caddy：basic_auth 内联 bcrypt，可校验回明文
	caddyLines := svc.renderCaddyAuthLines(m, "\t")
	if !strings.Contains(caddyLines, "basic_auth {") {
		t.Fatalf("caddy 授权行缺少 basic_auth: %q", caddyLines)
	}
	idx := strings.Index(caddyLines, "u1 $2")
	if idx < 0 {
		t.Fatalf("caddy 授权行缺少 bcrypt 哈希: %q", caddyLines)
	}
	hash := strings.TrimSpace(caddyLines[idx+3:])
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("pw1")); err != nil {
		t.Fatalf("bcrypt 哈希应可校验回明文: %v", err)
	}

	// htpasswd 文件内容：{SHA} 格式
	sum := sha1.Sum([]byte("pw1"))
	hl := htpasswdLines(m)
	if len(hl) != 1 || strings.Compare(hl[0], "u1:{SHA}"+base64.StdEncoding.EncodeToString(sum[:])) != 0 {
		t.Fatalf("htpasswd 内容异常: %q", hl)
	}

	// 关闭授权：不渲染任何行
	m.AuthEnabled = `off`
	if got := svc.renderNginxAuthLines("nginx", m, "\t"); strings.Compare(got, ``) != 0 {
		t.Fatalf("关闭授权不应渲染: %q", got)
	}
	if got := svc.renderCaddyAuthLines(m, "\t"); strings.Compare(got, ``) != 0 {
		t.Fatalf("关闭授权不应渲染 caddy 行: %q", got)
	}
}
