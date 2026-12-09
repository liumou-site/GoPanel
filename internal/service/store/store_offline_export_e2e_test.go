// store_offline_export_e2e_test.go 导出链路端到端单测：建库建记录后走
// 预览与配置生成，校验文件名规范、导出说明头与解析回读（binary 类型，不依赖 docker）。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"cnb.cool/liumou178/GoPanel/internal/config"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func TestStoreExportConfigEndToEnd(t *testing.T) {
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

	specSource := `
ident = "demo-bin"
name = "二进制演示"
version = "1.4.0"
type = "binary"
summary = "二进制应用"
arch = ["amd64", "arm64"]

[binary]
url = "https://example.com/demo-${ARCH}.tar.gz"
binary_path = "demo"
symlink = false
unit = """
[Unit]
Description=demo
[Service]
ExecStart=/usr/local/bin/demo
"""
`
	app := &storedata.App{
		RepoKey: `example-repo`, Ident: `demo-bin`, Name: `二进制演示`,
		Version: `1.5.0` /* 商店已发新版 */, Type: `binary`, Spec: specSource,
	}
	if err := storeapprepo.New().Upsert(app); err != nil {
		t.Fatalf(`登记应用失败: %v`, err)
	}
	if _, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{Ident: &app.Ident}); err != nil {
		t.Fatalf(`读取应用失败: %v`, err)
	}
	// 安装记录：实际安装 1.4.0
	if err := storeinstalledrepo.New().Upsert(&storedata.Installed{
		Ident: `demo-bin`, AppName: `二进制演示`, Version: `1.4.0`, Type: `binary`,
		RepoKey: `example-repo`, Status: `installed`,
		WorkDir: filepath.ToSlash(filepath.Join(`data`, `store`, `example-repo`, `demo-bin`)),
	}); err != nil {
		t.Fatalf(`登记安装记录失败: %v`, err)
	}
	installed, err := storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &app.Ident})
	if err != nil {
		t.Fatalf(`读取安装记录失败: %v`, err)
	}

	s := &StoreService{}
	preview, err := s.InstalledExportPreview(installed.Id)
	if err != nil {
		t.Fatalf(`导出预览失败: %v`, err)
	}
	wantBase := `gopanel-demo-bin-1.4.0-` + HostArch()
	if strings.Compare(preview.PackageName, wantBase+`-offline.tar.gz`) != 0 {
		t.Fatalf(`组合包文件名不符预期：%s`, preview.PackageName)
	}
	if strings.Compare(preview.ConfigName, `app.toml`) != 0 || strings.Compare(preview.ArchiveName, `app.tar.gz`) != 0 {
		t.Fatalf(`包内条目名不符预期：%s / %s`, preview.ConfigName, preview.ArchiveName)
	}
	if strings.Compare(preview.Arch, HostArch()) != 0 {
		t.Fatalf(`导出架构不符预期: %s`, preview.Arch)
	}
	if preview.Offline {
		t.Fatalf(`非离线导入应用 Offline 应为 false`)
	}
	// 工作目录未建（可执行文件缺失）：预览应报告问题而不是静默通过
	if len(preview.Problems) == 0 {
		t.Fatalf(`可执行文件缺失时应给出问题提示`)
	}
	// 补上可执行文件后问题消除
	workDir := t.TempDir()
	_ = os.MkdirAll(workDir, 0o750)
	if err := os.WriteFile(filepath.Join(workDir, `demo`), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf(`写可执行文件失败: %v`, err)
	}
	// 直接改安装记录工作目录指向临时目录（Upsert 按 ident 覆盖）
	if err := storeinstalledrepo.New().Upsert(&storedata.Installed{
		Ident: `demo-bin`, AppName: `二进制演示`, Version: `1.4.0`, Type: `binary`,
		RepoKey: `example-repo`, Status: `installed`, WorkDir: filepath.ToSlash(workDir),
	}); err != nil {
		t.Fatalf(`更新安装记录失败: %v`, err)
	}
	preview, err = s.InstalledExportPreview(installed.Id)
	if err != nil {
		t.Fatalf(`导出预览失败: %v`, err)
	}
	if len(preview.Problems) != 0 {
		t.Fatalf(`可执行文件存在后不应有问题：%v`, preview.Problems)
	}

	data, err := s.InstalledExportConfig(installed.Id)
	if err != nil {
		t.Fatalf(`生成配置文件失败: %v`, err)
	}
	if !strings.Contains(string(data), `# 由 GoPanel 应用商店导出的离线安装专用配置`) {
		t.Fatalf(`配置文件缺少导出说明头:\n%s`, string(data))
	}
	exported, err := ParseStoreApp(data)
	if err != nil {
		t.Fatalf(`导出配置无法解析（%v）\n%s`, err, string(data))
	}
	if got := strings.Join(exported.Arch, `,`); strings.Compare(got, HostArch()) != 0 {
		t.Errorf(`导出配置架构应仅当前宿主机（%s），实际：%s`, HostArch(), got)
	}
	if strings.Compare(exported.Type, `binary`) != 0 || len(exported.Types) != 1 {
		t.Errorf(`导出配置类型应单一化，实际：%v`, exported.Types)
	}
	if strings.Compare(exported.Version, `1.4.0`) != 0 {
		t.Errorf(`导出配置版本应取实际安装版本 1.4.0，实际：%s`, exported.Version)
	}
	if exported.Binary == nil || strings.Compare(exported.Binary.BinaryPath, `demo`) != 0 {
		t.Errorf(`导出配置 [binary] 段不符预期: %+v`, exported.Binary)
	}
}
