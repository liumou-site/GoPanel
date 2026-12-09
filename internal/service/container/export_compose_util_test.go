package container

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

func TestPortSpecProtocol(t *testing.T) {
	p80 := mustPort(t, "80/tcp")
	p53 := mustPort(t, "53/udp")
	cases := []struct {
		port network.Port
		bind network.PortBinding
		want string
	}{
		{p80, network.PortBinding{HostPort: "8080"}, "8080:80"},
		{p53, network.PortBinding{HostPort: "5353"}, "5353:53/udp"},
		{p80, network.PortBinding{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "8080"}, "127.0.0.1:8080:80"},
		{p80, network.PortBinding{HostIP: netip.MustParseAddr("127.0.0.1")}, "127.0.0.1::80"},
		{p80, network.PortBinding{}, "80"},
	}
	for _, tc := range cases {
		if got := portSpec(tc.port, tc.bind); strings.Compare(got, tc.want) != 0 {
			t.Fatalf(`portSpec 期望 %s 实际 %s`, tc.want, got)
		}
	}
}

func TestApplyVolumeDecls(t *testing.T) {
	c := sampleInspect(t)
	file, warnings := buildCompose(c, "web-demo")
	if file.Volumes["web-data"] == nil || !file.Volumes["web-data"].External {
		t.Fatalf(`命名卷未声明为 external: %+v`, file.Volumes)
	}
	if file.Volumes["/srv/conf"] != nil {
		t.Fatalf(`绑定挂载不应出现在顶层 volumes: %+v`, file.Volumes)
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "命名卷 web-data") {
			found = true
		}
	}
	if !found {
		t.Fatalf(`缺少命名卷告警: %v`, warnings)
	}
}

func TestApplyVolumeDeclsFromBinds(t *testing.T) {
	c := &container.InspectResponse{
		Config:     &container.Config{Image: "redis:7"},
		HostConfig: &container.HostConfig{Binds: []string{"redis-data:/data", "/etc/localtime:/etc/localtime:ro"}},
	}
	file, _ := buildCompose(c, "redis")
	if file.Volumes["redis-data"] == nil {
		t.Fatalf(`Binds 中的命名卷未声明: %+v`, file.Volumes)
	}
	if len(file.Volumes) != 1 {
		t.Fatalf(`绑定挂载被误判为命名卷: %+v`, file.Volumes)
	}
}

func TestBuildComposeUnmappedExpose(t *testing.T) {
	c := sampleInspect(t)
	c.HostConfig.PortBindings = network.PortMap{}
	file, _ := buildCompose(c, "web-demo")
	svc := file.Services["web-demo"]
	if len(svc.Ports) != 0 {
		t.Fatalf(`无映射时 ports 应为空: %v`, svc.Ports)
	}
	if len(svc.Expose) != 2 || strings.Compare(svc.Expose[0], "80") != 0 {
		t.Fatalf(`expose 错误: %v`, svc.Expose)
	}
}

func TestSanitizeServiceKey(t *testing.T) {
	cases := map[string]string{
		"web-demo": "web-demo",
		"my_app.1": "my_app-1",
		"项目容器":     "container",
		"---":      "container",
		"a b":      "a-b",
	}
	for in, want := range cases {
		if got := sanitizeServiceKey(in); strings.Compare(got, want) != 0 {
			t.Fatalf(`sanitizeServiceKey(%q)=%q 期望 %q`, in, got, want)
		}
	}
}

func TestByteSize(t *testing.T) {
	cases := map[int64]string{
		0:         "0B",
		512:       "512B",
		1024:      "1KiB",
		512 << 20: "512MiB",
		2 << 30:   "2GiB",
		1536:      "1.5KiB",
	}
	for in, want := range cases {
		if got := byteSize(in); strings.Compare(got, want) != 0 {
			t.Fatalf(`byteSize(%d)=%s 期望 %s`, in, got, want)
		}
	}
}
