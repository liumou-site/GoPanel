package container

import (
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
)

// mustPort 解析端口（测试辅助，非法直接失败）。
func mustPort(t *testing.T, s string) network.Port {
	t.Helper()
	p, err := network.ParsePort(s)
	if err != nil {
		t.Fatalf(`解析端口 %s 失败: %v`, s, err)
	}
	return p
}

// sampleInspect 构造一个字段覆盖较全的容器详情。
func sampleInspect(t *testing.T) *container.InspectResponse {
	t.Helper()
	stopTimeout := 10
	initEnabled := true
	return &container.InspectResponse{
		ID:   "abc1234567890def",
		Name: "/web-demo",
		Config: &container.Config{
			Image:       "nginx:1.27",
			Hostname:    "web",
			User:        "1000:1000",
			WorkingDir:  "/srv",
			Env:         []string{"TZ=Asia/Shanghai", "MODE=prod"},
			Cmd:         []string{"nginx", "-g", "daemon off;"},
			Entrypoint:  []string{"/docker-entrypoint.sh"},
			Tty:         true,
			OpenStdin:   true,
			Labels:      map[string]string{"app": "web"},
			StopSignal:  "SIGTERM",
			StopTimeout: &stopTimeout,
			ExposedPorts: network.PortSet{
				mustPort(t, "80/tcp"):  {},
				mustPort(t, "443/tcp"): {},
			},
			Healthcheck: &container.HealthConfig{
				Test:        []string{"CMD-SHELL", "curl -f http://localhost/ || exit 1"},
				Interval:    30 * time.Second,
				Timeout:     5 * time.Second,
				Retries:     3,
				StartPeriod: 10 * time.Second,
			},
		},
		HostConfig: &container.HostConfig{
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			Privileged:    true,
			Init:          &initEnabled,
			CapAdd:        []string{"NET_ADMIN"},
			Binds:         nil,
			PortBindings: network.PortMap{
				mustPort(t, "80/tcp"):  {{HostPort: "8080"}},
				mustPort(t, "443/tcp"): {{HostPort: "8443"}},
			},
			Mounts: []mount.Mount{
				{Type: mount.TypeVolume, Source: "web-data", Target: "/var/www"},
				{Type: mount.TypeBind, Source: "/srv/conf", Target: "/etc/nginx", ReadOnly: true},
				{Type: mount.TypeTmpfs, Target: "/tmp/cache", TmpfsOptions: &mount.TmpfsOptions{SizeBytes: 64 << 20}},
			},
			Resources: container.Resources{
				NanoCPUs: 2_000_000_000,
				Memory:   512 << 20,
				Ulimits:  []*container.Ulimit{{Name: "nofile", Soft: 1024, Hard: 2048}},
				Devices:  []container.DeviceMapping{{PathOnHost: "/dev/fuse", PathInContainer: "/dev/fuse", CgroupPermissions: "rwm"}},
			},
			LogConfig:   container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "10m"}},
			NetworkMode: "demo-net",
		},
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{
				"demo-net": {Aliases: []string{"web", "web.internal"}},
			},
		},
	}
}

func TestBuildComposeCoreFields(t *testing.T) {
	c := sampleInspect(t)
	file, warnings := buildCompose(c, "web-demo")
	svc := file.Services["web-demo"]
	if svc == nil {
		t.Fatal(`services 中缺少 web-demo`)
	}
	if strings.Compare(svc.Image, "nginx:1.27") != 0 || strings.Compare(svc.ContainerName, "web-demo") != 0 {
		t.Fatalf(`镜像/容器名错误: %+v`, svc)
	}
	if strings.Compare(svc.Restart, "unless-stopped") != 0 {
		t.Fatalf(`重启策略错误: %s`, svc.Restart)
	}
	if !svc.Privileged || svc.Init == nil || !*svc.Init {
		t.Fatal(`privileged/init 未保留`)
	}
	if len(svc.Ports) != 2 || strings.Compare(svc.Ports[0], "8080:80") != 0 {
		t.Fatalf(`端口映射错误: %v`, svc.Ports)
	}
	if len(svc.Expose) != 0 {
		t.Fatalf(`已映射端口不应出现在 expose: %v`, svc.Expose)
	}
	if svc.Healthcheck == nil || strings.Compare(svc.Healthcheck.Interval, "30s") != 0 {
		t.Fatalf(`健康检查错误: %+v`, svc.Healthcheck)
	}
	if strings.Compare(svc.StopGrace, "10s") != 0 || strings.Compare(svc.StopSignal, "SIGTERM") != 0 {
		t.Fatalf(`停止参数错误: %s %s`, svc.StopGrace, svc.StopSignal)
	}
	if svc.Logging == nil || strings.Compare(svc.Logging.Driver, "json-file") != 0 {
		t.Fatalf(`日志驱动错误: %+v`, svc.Logging)
	}
	if svc.Deploy == nil || strings.Compare(svc.Deploy.Resources.Limits.CPUs, "2") != 0 ||
		strings.Compare(svc.Deploy.Resources.Limits.Memory, "512MiB") != 0 {
		t.Fatalf(`资源限制错误: %+v`, svc.Deploy)
	}
	if len(svc.Volumes) != 2 {
		t.Fatalf(`挂载数量错误: %v`, svc.Volumes)
	}
	if strings.Compare(svc.Volumes[0], "/srv/conf:/etc/nginx:ro") != 0 {
		t.Fatalf(`绑定挂载未保留只读: %v`, svc.Volumes)
	}
	if strings.Compare(svc.Tmpfs[0], "/tmp/cache:size=64MiB") != 0 {
		t.Fatalf(`tmpfs 错误: %v`, svc.Tmpfs)
	}
	if strings.Compare(svc.Ulimits["nofile"], "1024:2048") != 0 {
		t.Fatalf(`ulimit 错误: %v`, svc.Ulimits)
	}
	if got := buildUlimits([]*container.Ulimit{{Name: "nproc", Soft: 4096, Hard: 4096}}); strings.Compare(got["nproc"], "4096") != 0 {
		t.Fatalf(`soft==hard 时应输出标量: %v`, got)
	}
	if len(svc.Devices) != 1 || strings.Compare(svc.Devices[0], "/dev/fuse:/dev/fuse:rwm") != 0 {
		t.Fatalf(`设备映射错误: %v`, svc.Devices)
	}
	if len(svc.Networks) != 1 || strings.Compare(svc.Networks[0], "demo-net") != 0 || strings.Compare(svc.NetworkMode, ``) != 0 {
		t.Fatalf(`网络错误: %v mode=%s`, svc.Networks, svc.NetworkMode)
	}
	if file.Networks["demo-net"] == nil || !file.Networks["demo-net"].External {
		t.Fatalf(`自定义网络应声明为 external: %+v`, file.Networks)
	}
	if len(warnings) == 0 {
		t.Fatal(`绑定挂载应产生「需确认路径」告警`)
	}
	content, err := file.Marshal()
	if err != nil {
		t.Fatalf(`序列化失败: %v`, err)
	}
	text := string(content)
	for _, want := range []string{"services:", "web-demo:", "nginx:1.27", "8080:80", "unless-stopped"} {
		if !strings.Contains(text, want) {
			t.Fatalf(`YAML 缺少 %q:\n%s`, want, text)
		}
	}
	if strings.Contains(text, "version:") {
		t.Fatalf(`不应输出已废弃的 version 字段:\n%s`, text)
	}
}

func TestBuildComposeNetworkModes(t *testing.T) {
	cases := []struct {
		mode     string
		wantMode string
	}{
		{"host", "host"},
		{"none", "none"},
	}
	for _, tc := range cases {
		c := sampleInspect(t)
		c.HostConfig.NetworkMode = container.NetworkMode(tc.mode)
		file, _ := buildCompose(c, "web-demo")
		svc := file.Services["web-demo"]
		if strings.Compare(svc.NetworkMode, tc.wantMode) != 0 {
			t.Fatalf(`network_mode 期望 %s 实际 %s`, tc.wantMode, svc.NetworkMode)
		}
		if len(svc.Networks) != 0 {
			t.Fatalf(`%s 模式不应输出 networks: %v`, tc.mode, svc.Networks)
		}
		if len(file.Networks) != 0 {
			t.Fatalf(`%s 模式不应声明顶层 networks`, tc.mode)
		}
	}
}

func TestBuildComposeMissingConfig(t *testing.T) {
	file, warnings := buildCompose(&container.InspectResponse{ID: "x", Name: "/broken"}, "broken")
	if file.Services["broken"] == nil {
		t.Fatal(`缺少服务定义`)
	}
	if len(warnings) != 1 {
		t.Fatalf(`应给出配置缺失告警: %v`, warnings)
	}
}
