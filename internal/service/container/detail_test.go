package container

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	dockerspec "github.com/moby/docker-image-spec/specs-go/v1"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// sampleContainerInspect 构造字段覆盖较全的容器 inspect 结果。
func sampleContainerInspect(t *testing.T) *container.InspectResponse {
	t.Helper()
	return &container.InspectResponse{
		ID:           "abc1234567890def",
		Name:         "/web-demo",
		Image:        "sha256:imageid",
		Created:      "2026-10-01T10:00:00Z",
		RestartCount: 2,
		Platform:     "linux",
		State: &container.State{
			Status:     container.StateRunning,
			Running:    true,
			ExitCode:   0,
			StartedAt:  "2026-10-01T10:00:05Z",
			FinishedAt: "0001-01-01T00:00:00Z",
		},
		Config: &container.Config{
			Image:      "nginx:1.27",
			Hostname:   "web",
			User:       "1000:1000",
			WorkingDir: "/srv",
			Env:        []string{"TZ=Asia/Shanghai", "MODE=prod"},
			Cmd:        []string{"nginx", "-g", "daemon off;"},
			Entrypoint: []string{"/docker-entrypoint.sh"},
			Labels:     map[string]string{"app": "web", "env": "prod"},
		},
		HostConfig: &container.HostConfig{
			Privileged:    true,
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			NetworkMode:   "bridge",
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeVolume, Name: "web-data", Source: "/var/lib/docker/volumes/web-data/_data", Destination: "/var/www", RW: true},
			{Type: mount.TypeBind, Source: "/srv/conf", Destination: "/etc/nginx", Mode: "ro", RW: false},
		},
		NetworkSettings: &container.NetworkSettings{
			Ports: network.PortMap{
				mustPort(t, "80/tcp"): {{HostPort: "8080"}},
				mustPort(t, "53/udp"): nil,
			},
			Networks: map[string]*network.EndpointSettings{
				"bridge": {
					NetworkID:   "netid1",
					IPAddress:   netip.MustParseAddr("172.17.0.2"),
					Gateway:     netip.MustParseAddr("172.17.0.1"),
					MacAddress:  network.HardwareAddr{0x02, 0x42, 0xac, 0x11, 0x00, 0x02},
					IPPrefixLen: 16,
					Aliases:     []string{"web"},
				},
			},
		},
	}
}

func TestBuildContainerDetail(t *testing.T) {
	d := buildContainerDetail(sampleContainerInspect(t))
	if strings.Compare(d.Name, "web-demo") != 0 {
		t.Fatalf(`容器名未去前导斜杠: %s`, d.Name)
	}
	if strings.Compare(d.State, "running") != 0 || !d.Running {
		t.Fatalf(`状态错误: %s/%v`, d.State, d.Running)
	}
	if strings.Compare(d.Image, "nginx:1.27") != 0 || strings.Compare(d.ImageID, "sha256:imageid") != 0 {
		t.Fatalf(`镜像字段错误: %s / %s`, d.Image, d.ImageID)
	}
	if strings.Compare(d.Created, "2026-10-01T10:00:00Z") != 0 || strings.Compare(d.StartedAt, "2026-10-01T10:00:05Z") != 0 {
		t.Fatalf(`时间字段错误: %s / %s`, d.Created, d.StartedAt)
	}
	if d.RestartCount != 2 || d.ExitCode != 0 {
		t.Fatalf(`重启/退出码错误: %d / %d`, d.RestartCount, d.ExitCode)
	}
	if strings.Compare(d.Entrypoint, "/docker-entrypoint.sh") != 0 || strings.Compare(d.Cmd, "nginx -g daemon off;") != 0 {
		t.Fatalf(`命令拼接错误: %s / %s`, d.Entrypoint, d.Cmd)
	}
	if len(d.Labels) != 2 || strings.Compare(d.Labels[0], "app=web") != 0 || strings.Compare(d.Labels[1], "env=prod") != 0 {
		t.Fatalf(`标签未排序输出: %v`, d.Labels)
	}
	if len(d.Mounts) != 2 || strings.Compare(d.Mounts[1].Mode, "ro") != 0 || d.Mounts[1].RW {
		t.Fatalf(`挂载字段错误: %+v`, d.Mounts)
	}
	if len(d.Ports) != 2 {
		t.Fatalf(`端口映射数量错误: %+v`, d.Ports)
	}
	if d.Ports[0].PrivatePort != 53 || strings.Compare(d.Ports[0].Type, "udp") != 0 || d.Ports[0].PublicPort != 0 {
		t.Fatalf(`未发布端口错误: %+v`, d.Ports[0])
	}
	if d.Ports[1].PrivatePort != 80 || d.Ports[1].PublicPort != 8080 || strings.Compare(d.Ports[1].Type, "tcp") != 0 {
		t.Fatalf(`已发布端口错误: %+v`, d.Ports[1])
	}
	if len(d.Networks) != 1 || strings.Compare(d.Networks[0].IPAddress, "172.17.0.2") != 0 ||
		strings.Compare(d.Networks[0].MacAddress, "02:42:ac:11:00:02") != 0 || d.Networks[0].IPPrefixLen != 16 {
		t.Fatalf(`网络字段错误: %+v`, d.Networks)
	}
}

func TestBuildContainerDetailDiskDir(t *testing.T) {
	c := sampleContainerInspect(t)
	c.Config.Labels = map[string]string{"gopanel.disk_dir": "/opt/gopanel/data/lxc/disk/119"}
	d := buildContainerDetail(c)
	if strings.Compare(d.DiskDir, "/opt/gopanel/data/lxc/disk/119") != 0 {
		t.Fatalf(`磁盘路径字段错误: %q`, d.DiskDir)
	}
}

func TestBuildContainerDetailNil(t *testing.T) {
	d := buildContainerDetail(nil)
	if d == nil || strings.Compare(d.ID, ``) != 0 {
		t.Fatalf(`nil 输入应返回空详情: %+v`, d)
	}
}

func TestBuildImageDetail(t *testing.T) {
	tagTime := time.Date(2026, 10, 2, 9, 30, 0, 0, time.UTC)
	res := &image.InspectResponse{
		ID:           "sha256:imageid",
		RepoTags:     []string{"nginx:1.27"},
		RepoDigests:  []string{"nginx@sha256:digest"},
		Comment:      "buildkit",
		Created:      "2026-10-01T00:00:00Z",
		Author:       "NGINX Docker Maintainers",
		Architecture: "amd64",
		Variant:      "v8",
		Os:           "linux",
		Size:         187_000_000,
		Metadata:     image.Metadata{LastTagTime: tagTime},
		Config: &dockerspec.DockerOCIImageConfig{
			ImageConfig: ocispec.ImageConfig{
				Entrypoint:   []string{"/docker-entrypoint.sh"},
				Cmd:          []string{"nginx", "-g", "daemon off;"},
				WorkingDir:   "/srv",
				User:         "root",
				Env:          []string{"PATH=/usr/bin"},
				Labels:       map[string]string{"maintainer": "nginx"},
				ExposedPorts: map[string]struct{}{"80/tcp": {}},
				Volumes:      map[string]struct{}{"/var/www": {}},
			},
		},
	}
	d := buildImageDetail(res)
	if strings.Compare(d.ID, "sha256:imageid") != 0 || len(d.Tags) != 1 || strings.Compare(d.Tags[0], "nginx:1.27") != 0 {
		t.Fatalf(`镜像标识字段错误: %+v`, d)
	}
	if d.SizeBytes != 187_000_000 || strings.Compare(d.Architecture, "amd64") != 0 || strings.Compare(d.Variant, "v8") != 0 {
		t.Fatalf(`大小/架构字段错误: %+v`, d)
	}
	if strings.Compare(d.LastTagTime, "2026-10-02T09:30:00Z") != 0 {
		t.Fatalf(`最近打标签时间错误: %s`, d.LastTagTime)
	}
	if strings.Compare(d.Entrypoint, "/docker-entrypoint.sh") != 0 || strings.Compare(d.Cmd, "nginx -g daemon off;") != 0 {
		t.Fatalf(`命令拼接错误: %s / %s`, d.Entrypoint, d.Cmd)
	}
	if len(d.ExposedPorts) != 1 || strings.Compare(d.ExposedPorts[0], "80/tcp") != 0 {
		t.Fatalf(`暴露端口错误: %v`, d.ExposedPorts)
	}
	if len(d.Volumes) != 1 || strings.Compare(d.Volumes[0], "/var/www") != 0 {
		t.Fatalf(`卷声明错误: %v`, d.Volumes)
	}
	if len(d.Labels) != 1 || strings.Compare(d.Labels[0], "maintainer=nginx") != 0 {
		t.Fatalf(`标签错误: %v`, d.Labels)
	}
}

func TestBuildImageDetailNil(t *testing.T) {
	d := buildImageDetail(nil)
	if d == nil || strings.Compare(d.ID, ``) != 0 {
		t.Fatalf(`nil 输入应返回空详情: %+v`, d)
	}
}

func TestParsePortNumber(t *testing.T) {
	cases := map[string]uint16{``: 0, `8080`: 8080, `abc`: 0, `70000`: 0, ` 443 `: 443}
	for in, want := range cases {
		if got := parsePortNumber(in); got != want {
			t.Fatalf(`parsePortNumber(%q) = %d，期望 %d`, in, got, want)
		}
	}
}
