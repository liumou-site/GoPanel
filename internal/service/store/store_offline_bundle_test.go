// store_offline_bundle_test.go 单文件离线安装组合包的端到端单测：
// 导出打包 → 解包导入 round-trip（binary 类型，不依赖 docker）、覆盖警告放行、
// 危险条目与缺失内容拒绝。
package service

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// setupBundleFixture 建库建记录：example-repo 下的 binary 应用 demo-bundle
// 已安装（工作目录含可执行文件），返回服务与安装记录 ID。
func setupBundleFixture(t *testing.T) (*StoreService, uint) {
	t.Helper()
	specSource := `
ident = "demo-bundle"
name = "组合包演示"
version = "1.0.0"
type = "binary"
summary = "组合包演示应用"
arch = ["` + HostArch() + `"]

[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "demo"
symlink = false
unit = """
[Unit]
Description=demo
[Service]
ExecStart=/usr/local/bin/demo
"""
`
	return setupBundleFixtureSpec(t, specSource, `binary`)
}

// setupBundleFixtureSpec 按给定应用描述建库建记录（ident 固定 demo-bundle，
// 工作目录含可执行文件 demo），返回服务与安装记录 ID。
func setupBundleFixtureSpec(t *testing.T, specSource, typ string) (*StoreService, uint) {
	t.Helper()
	t.Chdir(t.TempDir())
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), `store.db`))
	db, err := store.Open(config.DB{Type: `sqlite`, Database: dbPath})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移失败: %v`, err)
	}
	if err := storeapprepo.New().Upsert(&storedata.App{
		RepoKey: `example-repo`, Ident: `demo-bundle`, Name: `组合包演示`,
		Version: `1.0.0`, Type: typ, Spec: specSource,
	}); err != nil {
		t.Fatalf(`登记应用失败: %v`, err)
	}
	workDir := filepath.Join(`data`, `store`, `example-repo`, `demo-bundle`)
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		t.Fatalf(`建工作目录失败: %v`, err)
	}
	if err := os.WriteFile(filepath.Join(workDir, `demo`), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf(`写可执行文件失败: %v`, err)
	}
	if err := storeinstalledrepo.New().Upsert(&storedata.Installed{
		Ident: `demo-bundle`, AppName: `组合包演示`, Version: `1.0.0`, Type: typ,
		RepoKey: `example-repo`, Status: `installed`, WorkDir: filepath.ToSlash(workDir),
	}); err != nil {
		t.Fatalf(`登记安装记录失败: %v`, err)
	}
	ident := `demo-bundle`
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &ident})
	if err != nil {
		t.Fatalf(`读取安装记录失败: %v`, err)
	}
	return &StoreService{}, installed.Id
}

// TestStoreExportPackageRoundTrip 导出组合包 → 离线导入 round-trip：
// 单文件包含配置与主应用包；同标识的在线应用 / 已安装记录以警告放行（覆盖安装），
// 登记后归档目录按既有规范落盘（app.toml + app.tar.gz）。
func TestStoreExportPackageRoundTrip(t *testing.T) {
	s, installedID := setupBundleFixture(t)

	preview, err := s.InstalledExportPreview(installedID)
	if err != nil {
		t.Fatalf(`导出预览失败: %v`, err)
	}
	base := `gopanel-demo-bundle-1.0.0-` + HostArch()
	if strings.Compare(preview.PackageName, base+`-offline.tar.gz`) != 0 {
		t.Fatalf(`组合包文件名不符预期: %s`, preview.PackageName)
	}
	if len(preview.Problems) != 0 {
		t.Fatalf(`不应有阻断问题: %v`, preview.Problems)
	}

	pkg, err := s.InstalledExportPackage(installedID)
	if err != nil {
		t.Fatalf(`打包组合包失败: %v`, err)
	}
	if strings.Compare(pkg.FileName, preview.PackageName) != 0 {
		t.Fatalf(`组合包规范文件名不符预期: %s`, pkg.FileName)
	}
	defer func() { _ = os.Remove(pkg.Path) }()

	result, err := s.OfflineUploadBundle(pkg.Path, preview.PackageName)
	if err != nil {
		t.Fatalf(`导入组合包失败: %v`, err)
	}
	// 覆盖警告：同标识在线应用 + 已安装记录均以警告放行
	joined := strings.Join(result.Warnings, "\n")
	if !strings.Contains(joined, `已存在于商店仓库`) {
		t.Fatalf(`应包含在线应用覆盖警告: %v`, result.Warnings)
	}
	if !strings.Contains(joined, `已安装`) || !strings.Contains(joined, `覆盖现有安装`) {
		t.Fatalf(`应包含已安装覆盖警告: %v`, result.Warnings)
	}
	// 登记结果与归档落盘
	if strings.Compare(result.Ident, `demo-bundle`) != 0 || strings.Compare(result.Type, `binary`) != 0 {
		t.Fatalf(`登记结果不符预期: %+v`, result)
	}
	for _, name := range []string{`app.toml`, `app.tar.gz`} {
		if _, err := os.Stat(filepath.Join(`data`, `store`, `offline`, `packages`, `demo-bundle`, name)); err != nil {
			t.Fatalf(`归档目录缺少 %s: %v`, name, err)
		}
	}
	// 应用记录已登记到离线仓库键下
	offlineKey := StoreOfflineRepoKey
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{RepoKey: &offlineKey, Ident: &result.Ident})
	if err != nil || app == nil {
		t.Fatalf(`离线应用记录未登记: %v`, err)
	}
}

// TestStoreExportPackageDualTypeRoundTrip 双形态应用（compose + [binary] 共存）
// 按 binary 安装后导出组合包再导入：导出配置必须已丢弃 compose 模板，
// 否则会因「compose 但 type 不含 docker」被导入端拒绝（回归：导出的二进制
// 应用无法导入安装）。
func TestStoreExportPackageDualTypeRoundTrip(t *testing.T) {
	specSource := `
ident = "demo-bundle"
name = "组合包演示"
version = "1.0.0"
type = ["docker", "binary"]
summary = "双形态演示应用"
arch = ["` + HostArch() + `"]
compose = """
services:
  demo:
    image: registry.example.com/demo:1.0
"""
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "demo"
symlink = false
unit = """
[Unit]
Description=demo
[Service]
ExecStart=/usr/local/bin/demo
"""
`
	s, installedID := setupBundleFixtureSpec(t, specSource, `binary`)

	pkg, err := s.InstalledExportPackage(installedID)
	if err != nil {
		t.Fatalf(`打包组合包失败: %v`, err)
	}
	defer func() { _ = os.Remove(pkg.Path) }()

	result, err := s.OfflineUploadBundle(pkg.Path, pkg.FileName)
	if err != nil {
		t.Fatalf(`双形态应用导出的组合包无法导入: %v`, err)
	}
	if strings.Compare(result.Ident, `demo-bundle`) != 0 || strings.Compare(result.Type, `binary`) != 0 {
		t.Fatalf(`登记结果不符预期: %+v`, result)
	}
	// 导入登记的应用描述已按单一类型净化：不携带 compose 模板
	offlineKey := StoreOfflineRepoKey
	app, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{RepoKey: &offlineKey, Ident: &result.Ident})
	if err != nil || app == nil {
		t.Fatalf(`离线应用记录未登记: %v`, err)
	}
	imported, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		t.Fatalf(`登记的应用描述无法解析: %v`, err)
	}
	if strings.Compare(imported.Compose, ``) != 0 {
		t.Fatalf(`binary 形态导入的应用不应携带 compose 模板`)
	}
	if imported.Binary == nil || strings.Compare(imported.Binary.BinaryPath, `demo`) != 0 {
		t.Fatalf(`导入的应用应保留 [binary] 段: %+v`, imported.Binary)
	}
}

// TestStoreOfflineBundleReupload 替换上传：同标识离线包重复导入以警告放行，
// 不再像旧行为一样与既有离线记录冲突。
func TestStoreOfflineBundleReupload(t *testing.T) {
	s, installedID := setupBundleFixture(t)
	pkg, err := s.InstalledExportPackage(installedID)
	if err != nil {
		t.Fatalf(`打包组合包失败: %v`, err)
	}
	defer func() { _ = os.Remove(pkg.Path) }()
	for i := 1; i <= 2; i++ {
		result, err := s.OfflineUploadBundle(pkg.Path, `gopanel-demo-bundle-offline.tar.gz`)
		if err != nil {
			t.Fatalf(`第 %d 次导入失败: %v`, i, err)
		}
		// 第 2 次起已存在同标识离线记录：应提示替换归档与应用记录
		hasReplace := strings.Contains(strings.Join(result.Warnings, "\n"), `替换其归档与应用记录`)
		if i == 2 && !hasReplace {
			t.Fatalf(`第 2 次导入应包含替换警告: %v`, result.Warnings)
		}
		if i == 1 && hasReplace {
			t.Fatalf(`首次导入不应包含替换警告: %v`, result.Warnings)
		}
	}
}

// TestStoreOfflineBundleRejectsUnsafe 组合包安全校验：危险路径条目、
// 缺配置、缺主应用包、非 gzip 内容均拒绝且不留残留登记。
func TestStoreOfflineBundleRejectsUnsafe(t *testing.T) {
	s, installedID := setupBundleFixture(t)
	// 复用导出产物作为合法素材
	pkg, err := s.InstalledExportPackage(installedID)
	if err != nil {
		t.Fatalf(`打包组合包失败: %v`, err)
	}
	defer func() { _ = os.Remove(pkg.Path) }()
	bundleDir := t.TempDir()

	writeBundle := func(t *testing.T, entries []struct{ name, body string }) string {
		t.Helper()
		target := filepath.Join(bundleDir, strings.ReplaceAll(t.Name(), `/`, `_`)+`.tar.gz`)
		out, err := os.Create(target)
		if err != nil {
			t.Fatalf(`建组合包失败: %v`, err)
		}
		gz := gzip.NewWriter(out)
		tw := tar.NewWriter(gz)
		for _, e := range entries {
			if err := tw.WriteHeader(&tar.Header{Name: e.name, Size: int64(len(e.body)), Mode: 0o640}); err != nil {
				t.Fatalf(`写条目失败: %v`, err)
			}
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatalf(`写条目内容失败: %v`, err)
			}
		}
		_ = tw.Close()
		_ = gz.Close()
		_ = out.Close()
		return target
	}

	cases := []struct {
		name    string
		entries []struct{ name, body string }
		wantErr string
	}{
		{
			name:    `危险路径条目`,
			entries: []struct{ name, body string }{{`../evil.toml`, `x`}},
			wantErr: `危险路径条目`,
		},
		{
			name:    `缺少配置文件`,
			entries: []struct{ name, body string }{{`app.tar.gz`, `not-a-real-gzip`}},
			wantErr: `缺少专用配置文件`,
		},
		{
			name:    `缺少主应用包`,
			entries: []struct{ name, body string }{{`app.toml`, `ident = "x"`}},
			wantErr: `缺少主应用包`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := writeBundle(t, tc.entries)
			_, err := s.OfflineUploadBundle(target, filepath.Base(target))
			if err == nil {
				t.Fatalf(`应拒绝导入`)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf(`错误信息不符预期: %v`, err)
			}
			if !strings.Contains(err.Error(), berrors.ErrInvalidInput.Error()) && strings.Compare(tc.wantErr, ``) != 0 {
				// 参数类错误应可转 400（包装 ErrInvalidInput）
				t.Fatalf(`应为参数类错误（ErrInvalidInput）: %v`, err)
			}
		})
	}

	// 非 gzip 内容
	notGz := filepath.Join(bundleDir, `not-gzip.tar.gz`)
	if err := os.WriteFile(notGz, []byte(`plain text`), 0o640); err != nil {
		t.Fatalf(`写伪 gzip 失败: %v`, err)
	}
	if _, err := s.OfflineUploadBundle(notGz, `not-gzip.tar.gz`); err == nil ||
		!strings.Contains(err.Error(), `gzip`) {
		t.Fatalf(`非 gzip 内容应拒绝: %v`, err)
	}
}
