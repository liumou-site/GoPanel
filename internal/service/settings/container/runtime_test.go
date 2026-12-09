// runtime_test.go 容器引擎端点校验与类型推断的单测（纯函数，不依赖数据库）。
package container

import (
	"strings"
	"testing"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
)

// TestValidateRuntimeEndpoint 仅接受 unix:///绝对路径 与 tcp://主机:端口，且拒绝凭据。
func TestValidateRuntimeEndpoint(t *testing.T) {
	valid := map[string]string{
		``:                                 ``,
		`   `:                              ``,
		settingsdata.DefaultDockerEndpoint: settingsdata.DefaultDockerEndpoint,
		settingsdata.DefaultKiriEndpoint:   settingsdata.DefaultKiriEndpoint,
		`unix:///tmp/custom.sock`:          `unix:///tmp/custom.sock`,
		`tcp://127.0.0.1:2375`:             `tcp://127.0.0.1:2375`,
	}
	for in, want := range valid {
		got, err := ValidateRuntimeEndpoint(in)
		if err != nil {
			t.Errorf("ValidateRuntimeEndpoint(%q) 不应报错: %v", in, err)
			continue
		}
		if strings.Compare(got, want) != 0 {
			t.Errorf("ValidateRuntimeEndpoint(%q) = %q，期望 %q", in, got, want)
		}
	}

	invalid := []string{
		`ftp://127.0.0.1:2375`,
		`unix://relative/path.sock`,
		`unix:///tmp/x.sock?token=1`,
		`tcp://127.0.0.1`,
		`tcp://user:pass@127.0.0.1:2375`,
		`tcp://127.0.0.1:2375/path`,
		strings.Repeat(`a`, maxRuntimeEndpointLen+1),
	}
	for _, in := range invalid {
		if _, err := ValidateRuntimeEndpoint(in); err == nil {
			t.Errorf("ValidateRuntimeEndpoint(%q) 应被拒绝", in)
		}
	}
}

// TestDetectRuntimeKind Kiri / Podman 的自定义 socket 路径也能自动识别。
func TestDetectRuntimeKind(t *testing.T) {
	cases := map[string]string{
		settingsdata.DefaultDockerEndpoint:         settingsdata.KindDocker,
		settingsdata.DefaultKiriEndpoint:           settingsdata.KindKiri,
		settingsdata.DefaultPodmanEndpoint:         settingsdata.KindPodman,
		settingsdata.DefaultNerdctlEndpoint:        settingsdata.KindNerdctl,
		settingsdata.DefaultLXCEndpoint:            settingsdata.KindLXC,
		`unix:///srv/my-kiri/docker.sock`:          settingsdata.KindKiri,
		`unix:///run/user/1000/podman/podman.sock`: settingsdata.KindPodman,
		`tcp://127.0.0.1:2375`:                     settingsdata.KindDocker,
	}
	for endpoint, want := range cases {
		if got := DetectRuntimeKind(endpoint); strings.Compare(got, want) != 0 {
			t.Errorf("DetectRuntimeKind(%q) = %q，期望 %q", endpoint, got, want)
		}
	}
}
