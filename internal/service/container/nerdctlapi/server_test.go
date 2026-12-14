package nerdctlapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// fakeNerdctl 写一个最小 nerdctl 伪 CLI：只覆盖适配桥实际调用的子命令，
// 用于在没有 containerd 的 CI 环境验证 Docker API 路由与字段翻译。
func fakeNerdctl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
cmd="$1"
shift
case "$cmd" in
ps)
  echo c1
  ;;
create)
  echo c1
  ;;
inspect)
  echo '[{"Id":"c1","Name":"/demo","Created":"2026-01-02T03:04:05Z","State":{"Status":"running"},"Config":{"Image":"nginx:latest","Labels":{"role":"web"}},"NetworkSettings":{"Ports":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8081"}]}}}]'
  ;;
images)
  echo img1
  ;;
image)
  if [ "$1" = "inspect" ]; then
    echo '[{"Id":"sha256:img1","RepoTags":["nginx:latest"],"Created":"2026-01-02T03:04:05Z","Size":1234}]'
  elif [ "$1" = "prune" ]; then
    echo pruned
  fi
  ;;
network)
  if [ "$1" = "ls" ]; then
    echo bridge
  elif [ "$1" = "inspect" ]; then
    echo '[{"Id":"net1","Name":"bridge","Driver":"bridge","Scope":"local"}]'
  fi
  ;;
volume)
  if [ "$1" = "ls" ]; then
    echo vol1
  elif [ "$1" = "inspect" ]; then
    echo '[{"Name":"vol1","Driver":"local","Mountpoint":"/var/lib/containerd/vol1"}]'
  fi
  ;;
exec)
  echo ok
  ;;
pause|unpause)
  echo ok
  ;;
update)
  if [ -n "$FAKE_NERDCTL_ARGS" ]; then printf 'update %s\n' "$*" >> "$FAKE_NERDCTL_ARGS"; fi
  echo updated
  ;;
cp)
  if [ -n "$FAKE_NERDCTL_ARGS" ]; then printf 'cp %s\n' "$*" >> "$FAKE_NERDCTL_ARGS"; fi
  src="$1"; dest="$2"
  case "$src" in
    *:/. ) mkdir -p "$dest/etc"; echo root > "$dest/etc/hostname" ;;
    *:/etc/hostname ) echo hello > "$dest/hostname" ;;
    *:/etc ) mkdir -p "$dest/etc"; echo child > "$dest/etc/hostname" ;;
  esac
  ;;
events)
  echo '{"Timestamp":"2026-12-14T06:00:00.000000001Z","ID":"c1","Namespace":"default","Topic":"/tasks/start","Status":"start","Event":"{\"container_id\":\"c1\"}"}'
  echo '{"Timestamp":"2026-12-14T06:00:01.000000002Z","ID":"c1","Namespace":"default","Topic":"/tasks/exit","Status":"unknown","Event":"{\"container_id\":\"c1\",\"exit_status\":3}"}'
  echo '{"Timestamp":"2026-12-14T06:00:02.000000003Z","ID":"c2","Namespace":"moby","Topic":"/tasks/start","Status":"start","Event":"{\"container_id\":\"c2\"}"}'
  ;;
save)
  echo TARBALL
  ;;
build)
  if [ -n "$FAKE_NERDCTL_ARGS" ]; then printf 'build %s\n' "$*" >> "$FAKE_NERDCTL_ARGS"; fi
  echo 'step 1'
  echo 'step 2'
  ;;
stats)
  echo '{"ID":"c1","Name":"demo","CPUPerc":"12.50%","MemUsage":"10MiB / 100MiB","MemPerc":"10.00%"}'
  ;;
version)
  echo '2.1.3'
  echo 'time="2026-01-01T00:00:00Z" level=warning msg="buildctl not found"' >&2
  ;;
*)
  echo "unsupported: $cmd $*" >&2
  exit 1
  ;;
esac
`
	path := filepath.Join(dir, "nerdctl")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(`PATH`, dir+string(os.PathListSeparator)+os.Getenv(`PATH`))
	t.Setenv(`NERDCTL_NAMESPACE`, ``)
	t.Setenv(`CONTAINERD_ADDRESS`, ``)
	return dir
}

func getJSON(t *testing.T, url string, want any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s -> %d: %s", url, resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, want); err != nil {
		t.Fatalf("解析 %s 响应失败: %v (%s)", url, err, body)
	}
}

func TestBridgeCoreRoutes(t *testing.T) {
	fakeNerdctl(t)
	srv := httptest.NewServer(http.HandlerFunc(handle))
	defer srv.Close()

	var containers []struct {
		ID    string   `json:"Id"`
		Names []string `json:"Names"`
		State string   `json:"State"`
		Ports []struct {
			PrivatePort uint16 `json:"PrivatePort"`
			PublicPort  uint16 `json:"PublicPort"`
			Type        string `json:"Type"`
		} `json:"Ports"`
	}
	getJSON(t, srv.URL+`/v1.57/containers/json?all=1`, &containers)
	if len(containers) != 1 || strings.Compare(containers[0].ID, `c1`) != 0 || strings.Compare(containers[0].State, `running`) != 0 {
		t.Fatalf("容器列表异常: %+v", containers)
	}
	if len(containers[0].Ports) != 1 || containers[0].Ports[0].PublicPort != 8081 {
		t.Fatalf("端口映射异常: %+v", containers[0].Ports)
	}

	var images []struct {
		ID       string   `json:"Id"`
		RepoTags []string `json:"RepoTags"`
		Size     int64    `json:"Size"`
	}
	getJSON(t, srv.URL+`/v1.57/images/json`, &images)
	if len(images) != 1 || strings.Compare(images[0].ID, `sha256:img1`) != 0 || images[0].Size != 1234 {
		t.Fatalf("镜像列表异常: %+v", images)
	}

	var networks []map[string]any
	getJSON(t, srv.URL+`/v1.57/networks`, &networks)
	if len(networks) != 1 || networks[0][`Name`] != `bridge` {
		t.Fatalf("网络列表异常: %+v", networks)
	}

	var volumes struct {
		Volumes []map[string]any `json:"Volumes"`
	}
	getJSON(t, srv.URL+`/v1.57/volumes`, &volumes)
	if len(volumes.Volumes) != 1 || volumes.Volumes[0][`Name`] != `vol1` {
		t.Fatalf("卷列表异常: %+v", volumes)
	}

	var stats struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemUsage uint64 `json:"system_cpu_usage"`
		} `json:"cpu_stats"`
		MemoryStats struct {
			Usage uint64 `json:"usage"`
			Limit uint64 `json:"limit"`
		} `json:"memory_stats"`
	}
	getJSON(t, srv.URL+`/v1.57/containers/c1/stats?stream=false`, &stats)
	if stats.CPUStats.SystemUsage != 1000 || stats.CPUStats.CPUUsage.TotalUsage != 12500 {
		t.Fatalf("CPU 统计翻译异常: %+v", stats.CPUStats)
	}
	if stats.MemoryStats.Usage != 10<<20 || stats.MemoryStats.Limit != 100<<20 {
		t.Fatalf("内存统计翻译异常: %+v", stats.MemoryStats)
	}
}

func TestBridgeVersionPrefixAndCreate(t *testing.T) {
	fakeNerdctl(t)
	var created string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/containers/create`) {
			created = r.URL.Query().Get(`name`)
		}
		handle(w, r)
	}))
	defer srv.Close()

	resp, err := http.Post(srv.URL+`/v1.57/containers/create?name=demo`,
		`application/json`, strings.NewReader(`{"Image":"nginx:latest","Cmd":["nginx","-g","daemon off;"],"HostConfig":{"PortBindings":{"80/tcp":[{"HostPort":"8081"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("创建容器返回 %d: %s", resp.StatusCode, body)
	}
	if strings.Compare(created, `demo`) != 0 {
		t.Fatalf("create 请求未带 name 参数: %q", created)
	}
}

func TestBridgePingUsesVersionPrefix(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(handle))
	defer srv.Close()
	resp, err := http.Get(srv.URL + `/v1.57/_ping`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || strings.Compare(resp.Header.Get(`API-Version`), `1.57`) != 0 {
		t.Fatalf("ping 失败: %d %v", resp.StatusCode, resp.Header)
	}
}

func TestMobyClientAgainstBridge(t *testing.T) {
	fakeNerdctl(t)
	srv := httptest.NewServer(http.HandlerFunc(handle))
	defer srv.Close()
	host := `tcp://` + strings.TrimPrefix(srv.URL, `http://`)
	cli, err := client.New(client.WithHost(host), client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		t.Fatalf("moby ContainerList: %v", err)
	}
	if len(containers.Items) != 1 || strings.Compare(containers.Items[0].ID, `c1`) != 0 {
		t.Fatalf("moby 容器列表异常: %+v", containers.Items)
	}
	images, err := cli.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		t.Fatalf("moby ImageList: %v", err)
	}
	if len(images.Items) != 1 || strings.Compare(images.Items[0].ID, `sha256:img1`) != 0 {
		t.Fatalf("moby 镜像列表异常: %+v", images.Items)
	}
	volumes, err := cli.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		t.Fatalf("moby VolumeList: %v", err)
	}
	if len(volumes.Items) != 1 || strings.Compare(volumes.Items[0].Name, `vol1`) != 0 {
		t.Fatalf("moby 卷列表异常: %+v", volumes.Items)
	}
	networks, err := cli.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		t.Fatalf("moby NetworkList: %v", err)
	}
	if len(networks.Items) != 1 || strings.Compare(networks.Items[0].Name, `bridge`) != 0 {
		t.Fatalf("moby 网络列表异常: %+v", networks.Items)
	}
	inspect, err := cli.ContainerInspect(ctx, `c1`, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatalf("moby ContainerInspect: %v", err)
	}
	if strings.Compare(strings.TrimPrefix(inspect.Container.Name, `/`), `demo`) != 0 || inspect.Container.Config == nil || strings.Compare(inspect.Container.Config.Image, `nginx:latest`) != 0 {
		t.Fatalf("moby 容器详情异常: %+v", inspect.Container)
	}
	du, err := cli.DiskUsage(ctx, client.DiskUsageOptions{Containers: true, Images: true, Volumes: true})
	if err != nil {
		t.Fatalf("moby DiskUsage: %v", err)
	}
	if du.Images.TotalSize != 1234 || du.Images.TotalCount != 1 || du.Volumes.TotalCount != 1 || du.Containers.TotalCount != 1 {
		t.Fatalf("moby 磁盘占用异常: %+v", du)
	}
	execID, err := cli.ExecCreate(ctx, `c1`, client.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: []string{`echo`, `ok`}})
	if err != nil {
		t.Fatalf("moby ExecCreate: %v", err)
	}
	attach, err := cli.ExecAttach(ctx, execID.ID, client.ExecAttachOptions{})
	if err != nil {
		t.Fatalf("moby ExecAttach: %v", err)
	}
	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, &out, attach.Reader); err != nil {
		t.Fatalf("moby Exec stdcopy: %v", err)
	}
	attach.Close()
	if strings.Compare(strings.TrimSpace(out.String()), "ok") != 0 {
		t.Fatalf("moby exec 输出异常: %q", out.String())
	}
	stats, err := cli.ContainerStats(ctx, `c1`, client.ContainerStatsOptions{})
	if err != nil {
		t.Fatalf("moby ContainerStats: %v", err)
	}
	defer func() { _ = stats.Body.Close() }()
	var st container.StatsResponse
	if err := json.NewDecoder(stats.Body).Decode(&st); err != nil {
		t.Fatalf("moby stats 解码: %v", err)
	}
	if st.CPUStats.SystemUsage != 1000 {
		t.Fatalf("moby stats 内容异常: %+v", st.CPUStats)
	}
}

// TestVersionResponseIgnoresStderrWarning 防止 nerdctl 成功时的 stderr warning
// 混入 /version 的 Version / Components 字段（真实 nerdctl 缺少 buildctl 时会输出）。
func TestVersionResponseIgnoresStderrWarning(t *testing.T) {
	fakeNerdctl(t)
	req := httptest.NewRequest(http.MethodGet, `/version`, nil)
	rec := httptest.NewRecorder()
	handle(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(`/version 应 200，实际 %d: %s`, rec.Code, rec.Body.String())
	}
	var got struct {
		Version    string              `json:"Version"`
		Components []map[string]string `json:"Components"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf(`解析 /version 失败: %v`, err)
	}
	if strings.Compare(got.Version, `2.1.3`) != 0 {
		t.Fatalf(`Version 被 stderr 污染: %q`, got.Version)
	}
	if len(got.Components) != 1 || strings.Compare(got.Components[0][`Version`], `2.1.3`) != 0 {
		t.Fatalf(`Components 版本异常: %+v`, got.Components)
	}
}
