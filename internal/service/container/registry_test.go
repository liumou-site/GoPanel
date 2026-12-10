// registry_test.go 镜像仓库入参归一化 / 校验：纯函数，不触数据库与 Docker。
package container

import (
	"strings"
	"testing"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
)

func TestNormalizeRegistryURL(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   string
		scheme string
	}{
		{`无前缀`, `registry.example.com:5000`, `registry.example.com:5000`, ``},
		{`https 前缀`, `https://registry.example.com`, `registry.example.com`, `https`},
		{`http 前缀`, `http://192.168.1.10:5000/`, `192.168.1.10:5000`, `http`},
		{`带空格`, `  Registry.Example.COM  `, `registry.example.com`, ``},
		{`尾部斜杠`, `registry.example.com/v2/`, `registry.example.com/v2`, ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, scheme := normalizeRegistryURL(tc.input)
			if strings.Compare(got, tc.want) != 0 || strings.Compare(scheme, tc.scheme) != 0 {
				t.Errorf("normalizeRegistryURL(%q) = (%q, %q), want (%q, %q)",
					tc.input, got, scheme, tc.want, tc.scheme)
			}
		})
	}
}

func TestValidateRegistryInput(t *testing.T) {
	t.Run(`合法最小入参（协议由 https 前缀推断）`, func(t *testing.T) {
		in := &RegistryInput{Name: `自建`, URL: `https://reg.example.com`}
		if err := validateRegistryInput(in); err != nil {
			t.Fatalf("validateRegistryInput() err = %v", err)
		}
		if in.Protocol != registrydata.ProtocolHTTPS || strings.Compare(in.URL, `reg.example.com`) != 0 {
			t.Errorf("归一化结果 = %+v", in)
		}
	})
	t.Run(`http 前缀推断协议`, func(t *testing.T) {
		in := &RegistryInput{Name: `内网`, URL: `http://10.0.0.2:5000`}
		if err := validateRegistryInput(in); err != nil {
			t.Fatalf("validateRegistryInput() err = %v", err)
		}
		if in.Protocol != registrydata.ProtocolHTTP {
			t.Errorf("Protocol = %q, want http", in.Protocol)
		}
	})
	t.Run(`名称为空拒绝`, func(t *testing.T) {
		in := &RegistryInput{Name: `  `, URL: `reg.example.com`}
		if err := validateRegistryInput(in); err == nil {
			t.Fatal("名称为空应报错")
		}
	})
	t.Run(`地址为空拒绝`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `https://`}
		if err := validateRegistryInput(in); err == nil {
			t.Fatal("地址为空应报错")
		}
	})
	t.Run(`地址含路径拒绝`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `reg.example.com/v2`}
		if err := validateRegistryInput(in); err == nil {
			t.Fatal("地址含路径应报错")
		}
	})
	t.Run(`裸 IPv6 拒绝并提示方括号形态`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `fd00::1:5000`}
		err := validateRegistryInput(in)
		if err == nil || !strings.Contains(err.Error(), `[IPv6]`) {
			t.Fatalf("裸 IPv6 应报错并提示方括号形态, err = %v", err)
		}
	})
	t.Run(`IPv6 方括号形态合法`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `[fd00::1]:5000`}
		if err := validateRegistryInput(in); err != nil {
			t.Fatalf("IPv6 方括号形态应合法, err = %v", err)
		}
	})
	t.Run(`协议取值非法拒绝`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `reg.example.com`, Protocol: registrydata.Protocol(`ftp`)}
		if err := validateRegistryInput(in); err == nil {
			t.Fatal("协议 ftp 应报错")
		}
	})
	t.Run(`启用认证缺用户名拒绝`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `reg.example.com`, Auth: true, Password: `p`}
		if err := validateRegistryInput(in); err == nil {
			t.Fatal("启用认证缺用户名应报错")
		}
	})
	t.Run(`关闭认证时清除凭据`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `reg.example.com`, Auth: false, Username: `u`, Password: `p`}
		if err := validateRegistryInput(in); err != nil {
			t.Fatalf("validateRegistryInput() err = %v", err)
		}
		if strings.Compare(in.Username, ``) != 0 || strings.Compare(in.Password, ``) != 0 {
			t.Errorf("关闭认证应清除凭据, got %+v", in)
		}
	})
	t.Run(`非法协议错误为领域错误`, func(t *testing.T) {
		in := &RegistryInput{Name: `x`, URL: `reg.example.com`, Protocol: registrydata.Protocol(`ftp`)}
		if err := validateRegistryInput(in); err == nil {
			t.Fatal("应报错")
		}
	})
}

func TestValidRegistryHost(t *testing.T) {
	valid := []string{`docker.io`, `reg.example.com`, `10.0.0.2`, `10.0.0.2:5000`, `[fd00::1]:5000`, `localhost`}
	invalid := []string{``, `:5000`, `bad host`, `host_name`, `host:port:x`}
	for _, v := range valid {
		if err := validRegistryHost(v); err != nil {
			t.Errorf("validRegistryHost(%q) err = %v, want nil", v, err)
		}
	}
	for _, v := range invalid {
		if err := validRegistryHost(v); err == nil {
			t.Errorf("validRegistryHost(%q) 应报错", v)
		}
	}
}
