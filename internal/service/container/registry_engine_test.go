// registry_engine_test.go 镜像仓库绑定引擎的入参校验与按引擎凭据匹配。
package container

import (
	"testing"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

func TestNormalizeRegistryEngines(t *testing.T) {
	docker := `unix:///run/docker.sock`
	kiri := `unix:///run/kiri/docker.sock`
	cases := []struct {
		name    string
		input   []string
		want    int
		wantErr bool
	}{
		{name: `空绑定`, input: nil, want: 0},
		{name: `去重`, input: []string{docker, ` ` + docker + ` `, kiri}, want: 2},
		{name: `四种兼容引擎`, input: []string{
			`unix:///run/docker.sock`, `unix:///run/kiri/docker.sock`,
			`unix:///run/podman/podman.sock`, `unix:///run/gopanel/nerdctl.sock`,
		}, want: 4},
		{name: `拒绝 LXC`, input: []string{`unix:///run/gopanel/lxc.sock`}, wantErr: true},
		{name: `拒绝非法地址`, input: []string{`/run/docker.sock`}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeRegistryEngines(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf(`应拒绝绑定 %v`, tc.input)
				}
				return
			}
			if err != nil || len(got) != tc.want {
				t.Fatalf(`normalizeRegistryEngines(%v) = %v, %v`, tc.input, got, err)
			}
		})
	}
}

func TestRegistryEngineBound(t *testing.T) {
	docker := `unix:///run/docker.sock`
	kiri := `unix:///run/kiri/docker.sock`
	if !registryEngineBound(nil, docker, docker) {
		t.Fatal(`未绑定仓库应命中默认引擎`)
	}
	if registryEngineBound(nil, kiri, docker) {
		t.Fatal(`未绑定仓库不应命中非默认引擎`)
	}
	if !registryEngineBound([]string{kiri}, kiri, docker) {
		t.Fatal(`绑定仓库应命中绑定引擎`)
	}
	if registryEngineBound([]string{kiri}, docker, docker) {
		t.Fatal(`绑定仓库不应命中未绑定引擎`)
	}
}

func TestRegistryAuthFromRowsAt(t *testing.T) {
	t.Setenv(secret.EnvKey, `registry-engine-bind-test-key`)
	stored, err := secret.Encrypt(`token`, secret.ContextRegistryCredential)
	if err != nil {
		t.Fatal(err)
	}
	rows := []*registrydata.Registry{{
		Id: 9, URL: `harbor.local`, Auth: true, Username: `admin`, Password: stored,
	}}
	docker := `unix:///run/docker.sock`
	kiri := `unix:///run/kiri/docker.sock`
	bindings := map[uint][]string{9: {kiri}}
	image := `harbor.local/team/app:1`

	if info, err := registryAuthFromRowsAt(registryAuthRowsParams{image: image, endpoint: docker, defaultEndpoint: docker, rows: rows, bindings: bindings}); err != nil || info != nil {
		t.Fatalf(`绑定 Kiri 的仓库不应给 Docker 提供凭据: info=%v err=%v`, info, err)
	}
	info, err := registryAuthFromRowsAt(registryAuthRowsParams{image: image, endpoint: kiri, defaultEndpoint: docker, rows: rows, bindings: bindings})
	if err != nil || info == nil {
		t.Fatalf(`绑定 Kiri 的仓库应在 Kiri 命中: info=%v err=%v`, info, err)
	}
	info, err = registryAuthFromRowsAt(registryAuthRowsParams{image: image, endpoint: docker, defaultEndpoint: docker, rows: rows})
	if err != nil || info == nil {
		t.Fatalf(`未绑定仓库应在默认引擎命中: info=%v err=%v`, info, err)
	}
	if info, err = registryAuthFromRowsAt(registryAuthRowsParams{image: image, endpoint: kiri, defaultEndpoint: docker, rows: rows}); err != nil || info != nil {
		t.Fatalf(`未绑定仓库不应在其它引擎命中: info=%v err=%v`, info, err)
	}
}
