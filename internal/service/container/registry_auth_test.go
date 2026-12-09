// registry_auth_test.go 镜像仓库凭据匹配 / Docker 认证头注入。
package container

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	authconfig "github.com/moby/moby/api/pkg/authconfig"
	registrytypes "github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"
)

// decodeRegistryAuthForTest 只用于测试断言 AuthConfig 内容。
func decodeRegistryAuthForTest(encoded string) (*registrytypes.AuthConfig, error) {
	return authconfig.Decode(encoded)
}

type testPullProgress struct{}

func (*testPullProgress) Logf(string, ...any)               {}
func (*testPullProgress) ReplaceLog(string, string, ...any) {}
func (*testPullProgress) Command(string)                    {}

func TestRegistryHostForImage(t *testing.T) {
	tests := []struct {
		image string
		host  string
		ok    bool
	}{
		{`docker.cnb.cool/liumou_site/fgw/bastionhost/bastionhost:dev`, `docker.cnb.cool`, true},
		{`docker.cnb.cool:443/liumou_site/app:1`, `docker.cnb.cool`, true},
		{`nginx:1.27`, `docker.io`, true},
		{`docker.io/library/nginx:1.27`, `docker.io`, true},
		{`registry.example.com:5000/app:1`, `registry.example.com:5000`, true},
		{`[fd00::1]:443/app:1`, `[fd00::1]`, true},
		{`https://docker.cnb.cool/app:1`, ``, false},
		{``, ``, false},
	}
	for _, tt := range tests {
		host, ok := registryHostForImage(tt.image)
		if ok != tt.ok || strings.Compare(host, tt.host) != 0 {
			t.Fatalf(`registryHostForImage(%q) = (%q,%v)，期望 (%q,%v)`, tt.image, host, ok, tt.host, tt.ok)
		}
	}
}

// authFromRowsForTest 未绑定仓库在默认端点上的凭据匹配（原 registryAuthFromRows 的测试入口）。
func authFromRowsForTest(image string, rows []*registrydata.Registry) (*registryAuthInfo, error) {
	const defaultEndpoint = `unix:///var/run/docker.sock`
	return registryAuthFromRowsAt(registryAuthRowsParams{
		image: image, endpoint: defaultEndpoint, defaultEndpoint: defaultEndpoint, rows: rows,
	})
}

func TestRegistryAuthMatchesCNBCredential(t *testing.T) {
	t.Setenv(secret.EnvKey, `registry-auth-test-master-key`)
	stored, err := secret.Encrypt(`cnb-registry-token`, secret.ContextRegistryCredential)
	if err != nil {
		t.Fatalf(`加密测试凭据失败: %v`, err)
	}
	rows := []*registrydata.Registry{{
		Id:       7,
		Name:     `CNB`,
		URL:      `docker.cnb.cool`,
		Auth:     true,
		Username: `liumou_site`,
		Password: stored,
	}}
	info, err := authFromRowsForTest(`docker.cnb.cool/liumou_site/fgw/bastionhost/bastionhost:dev`, rows)
	if err != nil {
		t.Fatalf(`解析凭据失败: %v`, err)
	}
	if info == nil || strings.Compare(info.encoded, ``) == 0 {
		t.Fatal(`CNB 私有镜像未匹配到凭据`)
	}
	cfg, err := decodeRegistryAuthForTest(info.encoded)
	if err != nil {
		t.Fatalf(`解码 AuthConfig 失败: %v`, err)
	}
	if strings.Compare(cfg.Username, `liumou_site`) != 0 || strings.Compare(cfg.Password, `cnb-registry-token`) != 0 || strings.Compare(cfg.ServerAddress, `docker.cnb.cool`) != 0 {
		t.Fatalf(`AuthConfig 内容不符: %+v`, cfg)
	}
	if !shouldSendAuthToRef(info, `docker.cnb.cool/liumou_site/fgw/bastionhost/bastionhost:dev`) {
		t.Fatal(`原始仓库引用应携带凭据`)
	}
	if shouldSendAuthToRef(info, `docker.1ms.run/liumou_site/fgw/bastionhost/bastionhost:dev`) {
		t.Fatal(`镜像站引用不应携带 CNB 凭据`)
	}
}

func TestRegistryAuthSkipsAnonymousAndRejectsBrokenPassword(t *testing.T) {
	anonymous := []*registrydata.Registry{{
		Name: `public`, URL: `docker.cnb.cool`, Auth: false,
	}}
	if info, err := authFromRowsForTest(`docker.cnb.cool/a/b:1`, anonymous); err != nil || info != nil {
		t.Fatalf(`匿名仓库不应生成凭据: info=%+v err=%v`, info, err)
	}

	broken := []*registrydata.Registry{{
		Name: `broken`, URL: `docker.cnb.cool`, Auth: true, Username: `u`, Password: `not-cipher`,
	}}
	if _, err := authFromRowsForTest(`docker.cnb.cool/a/b:1`, broken); err == nil {
		t.Fatal(`损坏密码应返回明确错误`)
	}

	differentHost := []*registrydata.Registry{{
		Name: `other`, URL: `registry.example.com`, Auth: true, Username: `u`, Password: `x`,
	}}
	if info, err := authFromRowsForTest(`docker.cnb.cool/a/b:1`, differentHost); err != nil || info != nil {
		t.Fatalf(`不同仓库 host 不应匹配: info=%+v err=%v`, info, err)
	}
}

func TestPullImageSendsRegistryAuthHeader(t *testing.T) {
	engine := newFakeEngine(t)
	encoded := `encoded-registry-auth`
	engine.handle(`POST`, `/images/create`, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(registrytypes.AuthHeader); strings.Compare(got, encoded) != 0 {
			t.Errorf(`X-Registry-Auth = %q，期望 %q`, got, encoded)
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = io.WriteString(w, "{\"status\":\"Pulling from cnb\"}\n")
	})

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatalf(`创建 Docker 客户端失败: %v`, err)
	}
	defer func() { _ = cli.Close() }()

	if err := pullImageWithProgress(context.Background(), cli, pullTarget{
		image:        `docker.cnb.cool/liumou_site/fgw/bastionhost/bastionhost:dev`,
		registryAuth: encoded,
	}, &testPullProgress{}); err != nil {
		t.Fatalf(`带凭据拉取失败: %v`, err)
	}
}
