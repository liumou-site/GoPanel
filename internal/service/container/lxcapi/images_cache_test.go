package lxcapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRemoteFixture(t *testing.T, root, id string) string {
	t.Helper()
	dir := filepath.Join(append([]string{root}, strings.Split(id, `/`)...)...)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, `rootfs.tar.xz`)
	if err := os.WriteFile(path, []byte(`rootfs`), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, `build_id`), []byte(`20260101_00:00`), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImageCacheRefresh(t *testing.T) {
	remote := t.TempDir()
	local := t.TempDir()
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, remote)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, local)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIRS`, ``)

	writeRemoteFixture(t, remote, `alpine/3.21/amd64/default`)
	if _, err := RefreshImages(); err != nil {
		t.Fatalf(`首次刷新: %v`, err)
	}
	if _, ok := findImageEntry(mustListImages(t), `alpine/3.21/amd64/default`); !ok {
		t.Fatal(`首次刷新后缺少镜像`)
	}

	// 启动缓存的语义：目录新增文件后，默认 ListImages 仍返回上次扫描结果。
	writeRemoteFixture(t, remote, `debian/13/amd64/default`)
	if _, ok := findImageEntry(mustListImages(t), `debian/13/amd64/default`); ok {
		t.Fatal(`未显式刷新时不应看到新增镜像`)
	}

	// 显式刷新后缓存更新。
	if _, err := RefreshImages(); err != nil {
		t.Fatalf(`显式刷新: %v`, err)
	}
	if _, ok := findImageEntry(mustListImages(t), `debian/13/amd64/default`); !ok {
		t.Fatal(`显式刷新后缺少新增镜像`)
	}
}

func TestDefaultLXCImagePaths(t *testing.T) {
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, ``)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, ``)
	if got := remoteImageRoot(); got != `/opt/gopanel/data/lxc/images` {
		t.Fatalf(`远程镜像目录=%q`, got)
	}
	if got := localImageRoot(); got != `/opt/gopanel/data/lxc/images/local` {
		t.Fatalf(`本地上传目录=%q`, got)
	}
}

func mustListImages(t *testing.T) []ImageEntry {
	t.Helper()
	items, err := ListImages()
	if err != nil {
		t.Fatal(err)
	}
	return items
}
