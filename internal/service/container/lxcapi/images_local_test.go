package lxcapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeBareTemplate 在目录根层写入一个裸归档文件。
func writeBareTemplate(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(`rootfs`), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestListBareLocalImageFromPanelDir 面板镜像目录根层的裸归档应直接出现在列表，
// 并能按 local/<目录键>/<名称> 查找与删除（对齐 PVE 模板缓存的文件模型）。
func TestListBareLocalImageFromPanelDir(t *testing.T) {
	root := t.TempDir()
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, root)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIRS`, ``)
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, t.TempDir())

	path := writeBareTemplate(t, root, `alpine-edge_3.21_amd64.tar.zst`)

	items, err := ListImages()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := findImageEntry(items, `local/panel/alpine-edge_3.21_amd64`)
	if !ok {
		t.Fatalf(`裸模板未出现在镜像列表: %+v`, items)
	}
	if strings.Compare(entry.Source, `local`) != 0 || strings.Compare(entry.Storage, localManagedLabel) != 0 ||
		strings.Compare(entry.File, filepath.Base(path)) != 0 {
		t.Fatalf(`裸模板元信息不正确: %+v`, entry)
	}

	got, err := FindImage(entry.ID)
	if err != nil {
		t.Fatalf(`按 ID 查找裸模板失败: %v`, err)
	}
	if strings.Compare(got.archive, path) != 0 || got.Size != int64(len(`rootfs`)) {
		t.Fatalf(`查找结果不正确: %+v`, got)
	}

	if err := RemoveImage(entry.ID); err != nil {
		t.Fatalf(`删除裸模板失败: %v`, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf(`删除后文件仍存在: %v`, err)
	}
}

// TestListBareLocalImageFromExtraDirs 自定义模板目录按目录键区分，允许同名模板并存。
func TestListBareLocalImageFromExtraDirs(t *testing.T) {
	panel := t.TempDir()
	extra := t.TempDir()
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, panel)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIRS`, extra)
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, t.TempDir())

	writeBareTemplate(t, panel, `debian-local.tar.xz`)
	writeBareTemplate(t, extra, `debian-local.tar.xz`)

	items, err := ListImages()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{`local/panel/debian-local`, `local/extra1/debian-local`} {
		entry, ok := findImageEntry(items, id)
		if !ok {
			t.Fatalf(`缺少 %s: %+v`, id, items)
		}
		if _, err := FindImage(entry.ID); err != nil {
			t.Fatalf(`查找 %s 失败: %v`, entry.ID, err)
		}
	}
}

// TestManagedLocalImageStillWorks 保留面板上传目录（子目录 + meta.json）的旧模型。
func TestManagedLocalImageStillWorks(t *testing.T) {
	root := t.TempDir()
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, root)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIRS`, ``)
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, t.TempDir())

	dir := filepath.Join(root, `uploaded`)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, `rootfs.tar.gz`)
	if err := os.WriteFile(archive, []byte(`rootfs`), 0o640); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(localImageMeta{
		Name: `uploaded`, Archive: `rootfs.tar.gz`, Original: `ubuntu-custom.tar.gz`,
		Size: 6, Created: 1700000000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, `meta.json`), meta, 0o640); err != nil {
		t.Fatal(err)
	}

	items, err := ListImages()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := findImageEntry(items, `local/uploaded`)
	if !ok {
		t.Fatalf(`上传镜像未出现在列表: %+v`, items)
	}
	if strings.Compare(entry.File, `ubuntu-custom.tar.gz`) != 0 || entry.Created != 1700000000 {
		t.Fatalf(`上传镜像元信息不正确: %+v`, entry)
	}
	if _, err := FindImage(entry.ID); err != nil {
		t.Fatalf(`查找上传镜像失败: %v`, err)
	}
}

func TestListBareLocalImageIgnoresNonArchive(t *testing.T) {
	root := t.TempDir()
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, root)
	t.Setenv(`GOPANEL_LXC_IMAGE_DIRS`, ``)
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, t.TempDir())

	writeBareTemplate(t, root, `not-an-image.txt`)
	writeBareTemplate(t, root, `.hidden.tar.xz`)
	writeBareTemplate(t, root, `bad name.tar.xz`)

	items, err := ListImages()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if strings.Compare(item.Source, `local`) == 0 {
			t.Fatalf(`不应列出非归档 / 非法名称: %+v`, item)
		}
	}
}

func TestFindBareLocalImageRejectsUnknownRoot(t *testing.T) {
	t.Setenv(`GOPANEL_LXC_IMAGE_DIR`, t.TempDir())
	t.Setenv(`GOPANEL_LXC_IMAGE_DIRS`, ``)
	t.Setenv(`GOPANEL_LXC_IMAGE_ROOT`, t.TempDir())

	if _, err := FindImage(`local/other/escape`); err == nil {
		t.Fatal(`未知目录键应拒绝`)
	}
	if err := RemoveImage(`local/panel/../escape`); err == nil {
		t.Fatal(`含路径分隔符的镜像名应拒绝`)
	}
}

func findImageEntry(items []ImageEntry, id string) (ImageEntry, bool) {
	for _, item := range items {
		if strings.Compare(item.ID, id) == 0 {
			return item, true
		}
	}
	return ImageEntry{}, false
}
