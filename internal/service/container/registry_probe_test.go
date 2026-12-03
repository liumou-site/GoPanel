// registry_probe_test.go 镜像仓库连接测试与双状态回填。
package container

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
)

func TestProbeRegistryNetwork(t *testing.T) {
	t.Setenv(`NO_PROXY`, `127.0.0.1,localhost`)
	for _, tc := range []struct {
		name       string
		statusCode int
		want       string
	}{
		{`2xx 可访问`, http.StatusOK, registrydata.StatusSuccess},
		{`401 可达但要求登录`, http.StatusUnauthorized, registrydata.StatusSuccess},
		{`500 端点异常`, http.StatusInternalServerError, registrydata.StatusFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.statusCode)
			}))
			defer srv.Close()
			u, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatalf(`解析测试地址失败: %v`, err)
			}
			status, message := probeRegistryNetwork(u.Scheme, u.Host)
			if status != tc.want || message == `` {
				t.Fatalf(`probeRegistryNetwork() = (%q,%q)，期望状态 %q`, status, message, tc.want)
			}
		})
	}
}

func TestTestRegistryAnonymous(t *testing.T) {
	t.Setenv(`NO_PROXY`, `127.0.0.1,localhost`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf(`解析测试地址失败: %v`, err)
	}
	result, err := (&Service{}).TestRegistry(0, &RegistryInput{
		URL: u.Host, Protocol: u.Scheme, Auth: false,
	})
	if err != nil {
		t.Fatalf(`匿名仓库连接测试失败: %v`, err)
	}
	if result.NetworkStatus != registrydata.StatusSuccess || result.AuthStatus != registrydata.StatusNotRequired {
		t.Fatalf(`匿名仓库测试结果异常: %+v`, result)
	}
}

func TestTestRegistryAuthMissingPassword(t *testing.T) {
	_, err := (&Service{}).TestRegistry(0, &RegistryInput{
		URL: `registry.example.com`, Protocol: registrydata.ProtocolHTTPS,
		Auth: true, Username: `u`,
	})
	if !errors.Is(err, ErrRegistryInvalidInput) {
		t.Fatalf(`新增认证仓库缺密码应返回参数错误，实际: %v`, err)
	}
}

func TestTestRegistryAuthenticated(t *testing.T) {
	t.Setenv(`NO_PROXY`, `127.0.0.1,localhost`)
	engine := newFakeEngine(t)
	engine.handleJSON(`POST`, `/auth`, http.StatusOK, map[string]string{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf(`解析测试地址失败: %v`, err)
	}
	result, err := (&Service{}).TestRegistry(0, &RegistryInput{
		URL: u.Host, Protocol: u.Scheme,
		Auth: true, Username: `u`, Password: `p`,
	})
	if err != nil {
		t.Fatalf(`认证仓库连接测试失败: %v`, err)
	}
	if result.NetworkStatus != registrydata.StatusSuccess || result.AuthStatus != registrydata.StatusSuccess {
		t.Fatalf(`认证仓库测试结果异常: %+v`, result)
	}
}

func TestNewRegistryItemStatusFallback(t *testing.T) {
	legacySuccess := newRegistryItem(&registrydata.Registry{
		URL: `registry.example.com`, Auth: true, Status: registrydata.StatusSuccess, Message: `检测通过`,
	})
	if legacySuccess.NetworkStatus != registrydata.StatusSuccess ||
		legacySuccess.AuthStatus != registrydata.StatusSuccess {
		t.Fatalf(`旧数据整体成功应回填到两路状态: %+v`, legacySuccess)
	}

	legacyFail := newRegistryItem(&registrydata.Registry{
		URL: `registry.example.com`, Auth: true, Status: registrydata.StatusFail, Message: `登录失败`,
	})
	if legacyFail.NetworkStatus != registrydata.StatusUnknown ||
		legacyFail.AuthStatus != registrydata.StatusFail {
		t.Fatalf(`旧认证仓库失败不应误判网络不可达: %+v`, legacyFail)
	}

	anonymous := newRegistryItem(&registrydata.Registry{
		URL: `registry.example.com`, Auth: false, Status: registrydata.StatusFail, Message: `探测失败`,
	})
	if anonymous.NetworkStatus != registrydata.StatusFail ||
		anonymous.AuthStatus != registrydata.StatusNotRequired {
		t.Fatalf(`匿名仓库旧数据回填异常: %+v`, anonymous)
	}
}
