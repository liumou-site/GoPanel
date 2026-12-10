package service

import (
	"strings"
	"testing"
)

func TestNormalizeStoreEngineMirror(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{``, ``, false},
		{` Podman `, `podman`, false},
		{`KIRI`, `kiri`, false},
		{`docker`, ``, true},
	}
	for _, tc := range cases {
		got, err := normalizeStoreEngineMirror(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf(`%q 应报错`, tc.in)
			}
			continue
		}
		if err != nil || strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`%q => %q, %v（期望 %q）`, tc.in, got, err, tc.want)
		}
	}
}

func TestParseStoreAppEngineMirror(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
type = "binary"
ident = "podman"
name = "Podman"
version = "v6.2.1"
engine_mirror = "podman"
[binary]
url = "https://example.com/podman-linux-${ARCH}.tar.gz"
binary_path = "podman-linux-${ARCH}/usr/local/bin/podman"
unit = "[Service]\nExecStart=${BINARY}"
`))
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if strings.Compare(spec.EngineMirror, `podman`) != 0 {
		t.Fatalf(`engine_mirror 解析错误: %q`, spec.EngineMirror)
	}
}

func TestStoreKiriMirrorURLs(t *testing.T) {
	got := storeKiriMirrorURLs([]string{`docker.1ms.run`, `https://mirror.example`, ` `})
	want := []string{`https://docker.1ms.run`, `https://mirror.example`}
	if len(got) != len(want) {
		t.Fatalf(`数量不一致: %v`, got)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Fatalf(`第 %d 项 = %q，期望 %q`, i, got[i], want[i])
		}
	}
}

func TestStorePodmanRootRel(t *testing.T) {
	got, err := storePodmanRootRel(`podman-linux-amd64/usr/local/bin/podman`)
	if err != nil || strings.Compare(got, `podman-linux-amd64`) != 0 {
		t.Fatalf(`root = %q, err = %v`, got, err)
	}
	if _, err := storePodmanRootRel(`podman/usr/bin/podman`); err == nil {
		t.Fatalf(`不符合静态归档布局时应报错`)
	}
}

func TestStorePodmanConfigs(t *testing.T) {
	root := `/opt/gopanel/apps/podman/podman-linux-amd64`
	containers := storePodmanContainersConf(root)
	for _, want := range []string{
		`helper_binaries_dir = ["/opt/gopanel/apps/podman/podman-linux-amd64/usr/local/lib/podman"`,
		`/usr/local/lib/podman/conmon`,
	} {
		if !strings.Contains(containers, want) {
			t.Fatalf(`containers.conf 缺少 %q：%s`, want, containers)
		}
	}
	storage := storePodmanStorageConf(root)
	if !strings.Contains(storage, `mount_program = "/opt/gopanel/apps/podman/podman-linux-amd64/usr/local/bin/fuse-overlayfs"`) {
		t.Fatalf(`storage.conf 的 mount_program 不正确：%s`, storage)
	}
	registries := storePodmanRegistriesConf([]string{`docker.1ms.run`, `mirror.example:5000`})
	for _, want := range []string{
		`location = "docker.io"`,
		`[[registry.mirror]]`,
		`location = "docker.1ms.run"`,
		`location = "mirror.example:5000"`,
	} {
		if !strings.Contains(registries, want) {
			t.Fatalf(`registries.conf 缺少 %q：%s`, want, registries)
		}
	}
	empty := storePodmanRegistriesConf(nil)
	if strings.Contains(empty, `[[registry.mirror]]`) {
		t.Fatalf(`空镜像池不应生成 mirror：%s`, empty)
	}
}
