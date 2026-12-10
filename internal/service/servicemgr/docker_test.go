package servicemgr

import (
	"archive/tar"
	"bytes"
	"reflect"
	"strings"
	"testing"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
)

// docker_test.go 挂载映射与 Docker API 辅助（tar 提取）测试。

func mp(t mount.Type, src, dst string) container.MountPoint {
	return container.MountPoint{Type: t, Source: src, Destination: dst, RW: true}
}

func TestPathWithinMount(t *testing.T) {
	cases := []struct {
		path, base string
		want       bool
	}{
		{`/etc/nginx`, `/etc/nginx`, true},
		{`/etc/nginx/nginx.conf`, `/etc/nginx`, true},
		{`/etc/nginxx`, `/etc/nginx`, false}, // 前缀相同但非目录边界
		{`/etc`, `/etc/nginx`, false},        // 父目录不算在内
		{`/etc/nginx/`, `/etc/nginx`, true},  // base 尾部斜杠归一
		{``, `/etc/nginx`, false},
	}
	for _, tc := range cases {
		if got := pathWithinMount(tc.path, tc.base); got != tc.want {
			t.Errorf("pathWithinMount(%q,%q) = %v, want %v", tc.path, tc.base, got, tc.want)
		}
	}
}

func TestMapToHostPathBind(t *testing.T) {
	mounts := []container.MountPoint{mp(mount.TypeBind, `/srv/nginx`, `/etc/nginx`)}
	host, via := mapToHostPath(`/etc/nginx/nginx.conf`, mounts)
	if strings.Compare(host, `/srv/nginx/nginx.conf`) != 0 || via != servicemgrdata.ReadViaBind {
		t.Fatalf("bind 映射不符: host=%s via=%s", host, via)
	}
	// 容器内路径与挂载点重合 → 直接返回宿主机源目录
	host, _ = mapToHostPath(`/etc/nginx`, mounts)
	if strings.Compare(host, `/srv/nginx`) != 0 {
		t.Fatalf("挂载点自身映射不符: %s", host)
	}
	// 未覆盖的路径返回空
	if host, via = mapToHostPath(`/var/log`, mounts); strings.Compare(host, ``) != 0 || len(via) != 0 {
		t.Fatalf("未覆盖路径应返回空: %s %s", host, via)
	}
}

func TestMapToHostPathVolumeAndNesting(t *testing.T) {
	// 嵌套挂载时取最长匹配
	mounts := []container.MountPoint{
		mp(mount.TypeVolume, `/var/lib/docker/vols/app`, `/app`),
		mp(mount.TypeBind, `/srv/app/conf`, `/app/conf`),
	}
	host, via := mapToHostPath(`/app/conf/nginx.conf`, mounts)
	if strings.Compare(host, `/srv/app/conf/nginx.conf`) != 0 || via != servicemgrdata.ReadViaBind {
		t.Fatalf("嵌套挂载应取最长匹配: %s %s", host, via)
	}
	host, via = mapToHostPath(`/app/data.db`, mounts)
	if strings.Compare(host, `/var/lib/docker/vols/app/data.db`) != 0 || via != servicemgrdata.ReadViaVolume {
		t.Fatalf("volume 映射不符: %s %s", host, via)
	}
	// 非 bind/volume 类型（tmpfs 等）不参与映射
	host, _ = mapToHostPath(`/run/x`, []container.MountPoint{mp(mount.TypeTmpfs, `/tmpfs`, `/run`)})
	if strings.Compare(host, ``) != 0 {
		t.Fatalf("tmpfs 不应参与映射: %s", host)
	}
}

func TestContainerNameOf(t *testing.T) {
	if got := containerNameOf(&container.Summary{Names: []string{`/web-1`}}); strings.Compare(got, `web-1`) != 0 {
		t.Fatalf("应去掉 / 前缀: %q", got)
	}
	if got := containerNameOf(&container.Summary{}); strings.Compare(got, ``) != 0 {
		t.Fatalf("无名称应返回空: %q", got)
	}
}

func TestContainerInfoOf(t *testing.T) {
	c := makeSummary(`abc`, `nginx:1.25`, `running`, true)
	c.Mounts = []container.MountPoint{mp(mount.TypeBind, `/srv/x`, `/etc/x`)}
	info := containerInfoOf(&c)
	if strings.Compare(info.ID, `abc`) != 0 || strings.Compare(info.Name, `abc`) != 0 || strings.Compare(info.Image, `nginx:1.25`) != 0 ||
		strings.Compare(info.State, `running`) != 0 || !info.HostNetwork {
		t.Fatalf("容器信息组装不符: %+v", info)
	}
	if len(info.Mounts) != 1 || strings.Compare(info.Mounts[0].Type, `bind`) != 0 ||
		strings.Compare(info.Mounts[0].Source, `/srv/x`) != 0 || strings.Compare(info.Mounts[0].Destination, `/etc/x`) != 0 || !info.Mounts[0].RW {
		t.Fatalf("挂载信息组装不符: %+v", info.Mounts)
	}
}

func tarBytes(t *testing.T, entries []tar.Header, fileData string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range entries {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatalf("写 tar 头失败: %v", err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(fileData)); err != nil {
				t.Fatalf("写 tar 内容失败: %v", err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("关闭 tar 失败: %v", err)
	}
	return buf.Bytes()
}

func TestExtractRegularFile(t *testing.T) {
	data := tarBytes(t, []tar.Header{
		{Name: `etc/`, Typeflag: tar.TypeDir},
		{Name: `etc/nginx.conf`, Typeflag: tar.TypeReg, Size: int64(len(`conf-body`))},
	}, `conf-body`)
	got, err := extractRegularFile(bytes.NewReader(data))
	if err != nil || strings.Compare(string(got), `conf-body`) != 0 {
		t.Fatalf("应提取首个普通文件内容: %s err=%v", got, err)
	}
	// 无普通文件 → 报错
	empty := tarBytes(t, []tar.Header{{Name: `dir/`, Typeflag: tar.TypeDir}}, ``)
	if _, err := extractRegularFile(bytes.NewReader(empty)); err == nil {
		t.Fatal("无普通文件时应报错")
	}
}

func TestListTarConfNames(t *testing.T) {
	data := tarBytes(t, []tar.Header{
		{Name: `./`, Typeflag: tar.TypeDir},
		{Name: `./default.conf`, Typeflag: tar.TypeReg},
		{Name: `./other.txt`, Typeflag: tar.TypeReg},
		{Name: `./sub/nested.conf`, Typeflag: tar.TypeReg},
	}, ``)
	got, err := listTarConfNames(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("列取 .conf 失败: %v", err)
	}
	// 仅根目录（无子目录）下的 .conf 文件
	if !reflect.DeepEqual(got, []string{`default.conf`}) {
		t.Fatalf(".conf 列表不符: %#v", got)
	}
}
