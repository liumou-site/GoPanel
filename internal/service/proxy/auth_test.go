// auth_test.go 站点授权访问单元测试：用户合并/加密与渲染产物（htpasswd / basic_auth）。
// 主密钥经环境变量注入，保证加密可解密且测试不落密钥文件。
package proxy

import (
	"strings"
	"testing"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	"cnb.cool/liumou178/GoPanel/internal/secret"
)

func withMasterKey(t *testing.T) {
	t.Helper()
	t.Setenv(secret.EnvKey, "gopanel-test-master-key-auth-0123456789abcdef")
}

func TestPrepareAuthUsers(t *testing.T) {
	s := New()
	withMasterKey(t)

	// 未启用：清空用户
	m := &proxydata.ReverseProxy{AuthEnabled: `off`, AuthUsers: `[{"username":"a","password":"x"}]`}
	if err := s.PrepareAuthUsers(m, nil); err != nil {
		t.Fatalf("关闭授权不应报错: %v", err)
	}
	if strings.Compare(m.AuthUsers, ``) != 0 {
		t.Fatal("关闭授权应清空用户列表")
	}

	// 启用但无用户：报错
	m = &proxydata.ReverseProxy{AuthEnabled: `on`}
	if err := s.PrepareAuthUsers(m, nil); err == nil {
		t.Fatal("启用授权但无用户应报错")
	}

	// 新增用户：密码加密落库且可解密回明文
	m = &proxydata.ReverseProxy{AuthEnabled: `on`, AuthUsers: `[{"username":"alice","password":"p@ss"},{"username":"bob","password":"s3cret"}]`}
	if err := s.PrepareAuthUsers(m, nil); err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	users := m.ParseAuthUsers()
	if len(users) != 2 {
		t.Fatalf("应有 2 个用户: %+v", users)
	}
	plain, err := secret.Decrypt(users[0].Password, secret.ContextProxyAuthUser)
	if err != nil || strings.Compare(plain, "p@ss") != 0 {
		t.Fatalf("密码应可解密回明文: %q %v", plain, err)
	}

	// 编辑留空密码：沿用旧密文；新用户必须填密码
	old := &proxydata.ReverseProxy{AuthUsers: m.AuthUsers}
	next := &proxydata.ReverseProxy{AuthEnabled: `on`, AuthUsers: `[{"username":"alice","password":""},{"username":"carol","password":""}]`}
	if err := s.PrepareAuthUsers(next, old); err == nil {
		t.Fatal("新用户密码留空应报错")
	}
	next = &proxydata.ReverseProxy{AuthEnabled: `on`, AuthUsers: `[{"username":"alice","password":""},{"username":"carol","password":"new"}]`}
	if err := s.PrepareAuthUsers(next, old); err != nil {
		t.Fatalf("沿用旧密码合并失败: %v", err)
	}
	merged := next.ParseAuthUsers()
	if len(merged) != 2 || strings.Compare(merged[0].Username, "alice") != 0 || strings.Compare(merged[1].Username, "carol") != 0 {
		t.Fatalf("合并结果异常: %+v", merged)
	}
	if strings.Compare(merged[0].Password, users[0].Password) != 0 {
		t.Fatal("alice 的密文应原样沿用")
	}
}
