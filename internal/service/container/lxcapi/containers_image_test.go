package lxcapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupImageTestEnv 造一个临时 LXC 目录并重置 lxcPath 缓存。
func setupImageTestEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(`LXC_PATH`, dir)
	resetLXCPathForTest()
	t.Cleanup(resetLXCPathForTest)
	return dir
}

func TestImageMetaRoundTrip(t *testing.T) {
	dir := setupImageTestEnv(t)
	if err := os.MkdirAll(filepath.Join(dir, `c1`), 0o750); err != nil {
		t.Fatal(err)
	}
	image := ImageEntry{ID: `alpine/3.21/amd64/default`, Name: `lxc/alpine:3.21`}
	if err := writeImageMeta(`c1`, image); err != nil {
		t.Fatalf(`写镜像元数据失败: %v`, err)
	}
	meta, ok := readImageMeta(`c1`)
	if !ok || strings.Compare(meta.ID, image.ID) != 0 || strings.Compare(meta.Name, image.Name) != 0 {
		t.Fatalf(`读回镜像元数据不符: %+v ok=%v`, meta, ok)
	}
}

func TestImageInfoPriority(t *testing.T) {
	dir := setupImageTestEnv(t)
	for _, name := range []string{`meta`, `cfgkey`, `osrel`, `plain`} {
		if err := os.MkdirAll(filepath.Join(dir, name, `rootfs`, `etc`), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeImageMeta(`meta`, ImageEntry{ID: `local/ubuntu-22.04`, Name: `lxc/local:ubuntu-22.04`}); err != nil {
		t.Fatal(err)
	}
	// #nosec G306 -- 测试夹具。
	_ = os.WriteFile(filepath.Join(dir, `osrel`, `rootfs`, `etc`, `os-release`),
		[]byte("NAME=\"Alpine\"\nPRETTY_NAME=\"Alpine Linux v3.21\"\n"), 0o640)

	if got, id := imageInfo(`meta`, containerConfig{values: map[string]string{}}); strings.Compare(got, `lxc/local:ubuntu-22.04`) != 0 || strings.Compare(id, `local/ubuntu-22.04`) != 0 {
		t.Fatalf(`元数据优先级错误: %s / %s`, got, id)
	}
	if got, _ := imageInfo(`cfgkey`, containerConfig{values: map[string]string{`lxc.image`: `pve-image`}}); strings.Compare(got, `pve-image`) != 0 {
		t.Fatalf(`lxc.image 键未生效: %s`, got)
	}
	if got, _ := imageInfo(`osrel`, containerConfig{values: map[string]string{}}); strings.Compare(got, `Alpine Linux v3.21`) != 0 {
		t.Fatalf(`os-release 兜底未生效: %s`, got)
	}
	if got, _ := imageInfo(`plain`, containerConfig{values: map[string]string{}}); strings.Compare(got, `lxc`) != 0 {
		t.Fatalf(`最终兜底错误: %s`, got)
	}
}

func TestImageIDText(t *testing.T) {
	if got := imageIDText(`lxc/alpine:3.21`, `alpine/3.21/amd64/default`); strings.Compare(got, `alpine/3.21/amd64/default`) != 0 {
		t.Fatalf(`ID 未优先: %s`, got)
	}
	if got := imageIDText(`lxc/alpine:3.21`, ``); strings.Compare(got, `lxc/alpine:3.21`) != 0 {
		t.Fatalf(`空 ID 未回退名称: %s`, got)
	}
}
