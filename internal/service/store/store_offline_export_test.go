// store_offline_export_test.go 已安装应用导出离线安装包的单测：
// 文件名规范 / 描述回写往返 / 架构与镜像参数固化 / 归档排除项 / 历史归档清理。
package service

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestStoreExportBaseName 导出文件名公共段：净化非法字符并按规范拼接
func TestStoreExportBaseName(t *testing.T) {
	base := storeExportBaseName(`nginx-app`, `1.2.3`)
	if strings.Compare(base, `gopanel-nginx-app-1.2.3-`+HostArch()) != 0 {
		t.Fatalf(`基础文件名不符预期: %s`, base)
	}
	// 版本号里的 + 与空格折叠为 _，首尾符号修剪
	dirty := storeExportBaseName(`my.app`, `1.0.0+build 2`)
	if strings.Compare(dirty, `gopanel-my.app-1.0.0_build_2-`+HostArch()) != 0 {
		t.Fatalf(`非法字符未净化: %s`, dirty)
	}
	if strings.ContainsAny(dirty, `+ `) {
		t.Fatalf(`文件名含非法字符: %s`, dirty)
	}
	// 单文件组合包的规范后缀与包内条目名（与离线归档落盘规范一致）
	if strings.Compare(storeExportPackageName(base), base+`-offline.tar.gz`) != 0 {
		t.Fatalf(`组合包文件名不符预期: %s`, storeExportPackageName(base))
	}
	if strings.Compare(storeExportArchiveEntryName(StoreTypeDocker), storeOfflineDockerArchiveGzName) != 0 {
		t.Fatalf(`docker 包内条目名不符预期: %s`, storeExportArchiveEntryName(StoreTypeDocker))
	}
	if strings.Compare(storeExportArchiveEntryName(StoreTypeBinary), storeOfflineBinaryArchiveName) != 0 {
		t.Fatalf(`binary 包内条目名不符预期: %s`, storeExportArchiveEntryName(StoreTypeBinary))
	}
}

// TestStoreSpecMarshalTOMLRoundTrip 描述回写往返：全部声明段经 MarshalTOML 后
// 能被 ParseStoreApp 原样解析回来（离线导出的配置文件必须可被导入端解析）
func TestStoreExportSpecPinning(t *testing.T) {
	workDir := t.TempDir()
	envContent := strings.Join([]string{
		`TAG=1.27`,
		`PORT=9090`,
		`OTHER=keep`,
	}, "\n")
	if err := os.WriteFile(filepath.Join(workDir, `.env`), []byte(envContent), 0o600); err != nil {
		t.Fatalf(`写入 .env 失败: %v`, err)
	}
	source := `
ident = "demo-app"
version = "2.0.0"
type = "docker"
compose = """
services:
  demo:
    image: registry.example.com/demo:${TAG}
    ports:
      - "${PORT}:80"
"""
[[options]]
name = "TAG"
key = "TAG"
default = "1.0"
[[options]]
name = "OTHER"
key = "OTHER"
default = "orig"
[[channels]]
name = "stable"
image = "registry.example.com/demo:${TAG}"
default = true
arch = ["amd64", "arm64", "riscv64"]
`
	spec, err := ParseStoreApp([]byte(source))
	if err != nil {
		t.Fatalf(`解析源描述失败: %v`, err)
	}
	s := &StoreService{}
	src := &storeExportSource{
		spec:    spec,
		typ:     StoreTypeDocker,
		version: `2.1.0`,
		workDir: workDir,
	}
	exported := s.exportSpec(src)
	if got := strings.Join(exported.Arch, `,`); strings.Compare(got, HostArch()) != 0 {
		t.Errorf(`导出架构应仅保留当前宿主机架构（%s），实际：%s`, HostArch(), got)
	}
	if got := strings.Join(exported.Types, `,`); strings.Compare(got, `docker`) != 0 {
		t.Errorf(`导出类型应单一化，实际：%s`, got)
	}
	if strings.Compare(exported.Version, `2.1.0`) != 0 {
		t.Errorf(`导出版本应取实际安装版本，实际：%s`, exported.Version)
	}
	if strings.Compare(exported.Channels[0].Image, `registry.example.com/demo:1.27`) != 0 {
		t.Errorf(`渠道镜像应固化为 .env 渲染值，实际：%s`, exported.Channels[0].Image)
	}
	for _, opt := range exported.Options {
		switch opt.Key {
		case `TAG`:
			if strings.Compare(opt.Default, `1.27`) != 0 {
				t.Errorf(`镜像参数 TAG 应固化为实际值 1.27，实际：%v`, opt.Default)
			}
		case `OTHER`:
			if strings.Compare(opt.Default, `orig`) != 0 {
				t.Errorf(`非镜像参数 OTHER 应保持应用描述默认值，实际：%v`, opt.Default)
			}
		}
	}
	// 导出结果必须能被导入端原样解析（离线安装走同一解析链路）
	out, err := exported.MarshalTOML()
	if err != nil {
		t.Fatalf(`导出描述回写失败: %v`, err)
	}
	re, err := ParseStoreApp(out)
	if err != nil {
		t.Fatalf(`导出描述无法解析（%v）\n%s`, err, string(out))
	}
	if got := strings.Join(re.Arch, `,`); strings.Compare(got, HostArch()) != 0 {
		t.Errorf(`回读架构不符预期: %s`, got)
	}
	if strings.Compare(re.Channels[0].Image, `registry.example.com/demo:1.27`) != 0 {
		t.Errorf(`回读渠道镜像不符预期: %s`, re.Channels[0].Image)
	}
}

// TestStoreExportSpecDropsForeignSections 双形态应用（compose + [binary] 共存）
// 按单一类型导出时必须丢弃对侧描述段：binary 导出丢 compose、docker 导出丢
// [binary]，否则导出配置会被 ParseStoreApp 的一致性校验拒绝、无法导入。
func TestStoreExportSpecDropsForeignSections(t *testing.T) {
	source := `
ident = "demo-dual"
version = "2.0.0"
type = ["docker", "binary"]
compose = """
services:
  demo:
    image: registry.example.com/demo:1.0
"""
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "demo"
unit = """
[Service]
ExecStart=/usr/local/bin/demo
"""
`
	spec, err := ParseStoreApp([]byte(source))
	if err != nil {
		t.Fatalf(`解析双形态源描述失败: %v`, err)
	}
	s := &StoreService{}

	// binary 形态导出：compose 必须丢弃，[binary] 保留
	binExported := s.exportSpec(&storeExportSource{spec: spec, typ: StoreTypeBinary, version: `2.0.0`})
	if strings.Compare(binExported.Compose, ``) != 0 {
		t.Errorf(`binary 导出应丢弃 compose 模板，实际仍携带`)
	}
	if binExported.Binary == nil || strings.Compare(binExported.Binary.BinaryPath, `demo`) != 0 {
		t.Errorf(`binary 导出应保留 [binary] 段: %+v`, binExported.Binary)
	}
	binOut, err := binExported.MarshalTOML()
	if err != nil {
		t.Fatalf(`binary 导出描述回写失败: %v`, err)
	}
	if re, err := ParseStoreApp(binOut); err != nil {
		t.Fatalf(`binary 导出配置无法解析（%v）\n%s`, err, string(binOut))
	} else if strings.Compare(re.Type, `binary`) != 0 {
		t.Errorf(`回读类型不符预期: %s`, re.Type)
	}

	// docker 形态导出：[binary] 必须丢弃，compose 保留
	dockerExported := s.exportSpec(&storeExportSource{spec: spec, typ: StoreTypeDocker, version: `2.0.0`})
	if dockerExported.Binary != nil {
		t.Errorf(`docker 导出应丢弃 [binary] 段，实际仍携带: %+v`, dockerExported.Binary)
	}
	if strings.Compare(dockerExported.Compose, ``) == 0 {
		t.Errorf(`docker 导出应保留 compose 模板`)
	}
	dockerOut, err := dockerExported.MarshalTOML()
	if err != nil {
		t.Fatalf(`docker 导出描述回写失败: %v`, err)
	}
	if re, err := ParseStoreApp(dockerOut); err != nil {
		t.Fatalf(`docker 导出配置无法解析（%v）\n%s`, err, string(dockerOut))
	} else if strings.Compare(re.Type, `docker`) != 0 {
		t.Errorf(`回读类型不符预期: %s`, re.Type)
	}
}

// TestStoreImageTemplateKeys 镜像模板变量收集：${KEY} 与 ${KEY:-default} 两种写法
func TestStoreImageTemplateKeys(t *testing.T) {
	channels := []StoreChannel{{Name: `stable`, Image: `reg/a:${TAG}`}}
	keys := storeImageTemplateKeys("services:\n  app:\n    image: \"reg/b:${VER:-1.0}\"\n", channels)
	if _, ok := keys[`TAG`]; !ok {
		t.Errorf(`渠道镜像变量 TAG 未收集：%v`, keys)
	}
	if _, ok := keys[`VER`]; !ok {
		t.Errorf(`带默认值的镜像变量 VER 未收集：%v`, keys)
	}
	if len(keys) != 2 {
		t.Errorf(`收集结果不符预期：%v`, keys)
	}
}

// TestStoreExportTarWorkDir 工作目录打包：排除变量文件、保留相对路径与权限
func TestStoreExportTarWorkDir(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("Windows 无可执行权限位语义（目标环境 Linux），Windows 下跳过")
	}
	workDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workDir, `bin`, `sub`), 0o750); err != nil {
		t.Fatalf(`建目录失败: %v`, err)
	}
	files := map[string]struct {
		content string
		mode    os.FileMode
	}{
		"bin/demo":       {content: "#!/bin/sh\n", mode: 0o755},
		"README.md":      {content: "demo", mode: 0o644},
		".env":           {content: "SECRET=x\n", mode: 0o600},
		".env.example":   {content: "SECRET=\n", mode: 0o644},
		"bin/sub/nested": {content: "n", mode: 0o644},
	}
	for name, f := range files {
		path := filepath.Join(workDir, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(f.content), f.mode); err != nil {
			t.Fatalf(`写文件失败: %v`, err)
		}
	}
	target := filepath.Join(t.TempDir(), `out.tar.gz`)
	if err := storeExportTarWorkDir(workDir, target); err != nil {
		t.Fatalf(`打包失败: %v`, err)
	}
	entries, modes, err := readTarGzEntries(target)
	if err != nil {
		t.Fatalf(`读取打包结果失败: %v`, err)
	}
	for _, want := range []string{`bin`, `bin/demo`, `README.md`, `bin/sub`, `bin/sub/nested`} {
		found := false
		for _, e := range entries {
			if strings.Compare(e, want) == 0 {
				found = true
				break
			}
		}
		if !found {
			t.Errorf(`归档缺少条目 %s（实际：%v）`, want, entries)
		}
	}
	for _, banned := range []string{`.env`, `.env.example`} {
		for _, e := range entries {
			if strings.Compare(e, banned) == 0 {
				t.Errorf(`变量文件不应进入导出归档：%s`, e)
			}
		}
	}
	if modes[`bin/demo`] != 0o755 {
		t.Errorf(`可执行权限应保留，实际：%o`, modes[`bin/demo`])
	}
}

// readTarGzEntries 读取 gzip tar 归档的条目名与文件权限
func readTarGzEntries(path string) ([]string, map[string]os.FileMode, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	names := []string{}
	modes := map[string]os.FileMode{}
	for {
		hdr, next := tr.Next()
		if next == io.EOF {
			break
		}
		if next != nil {
			return nil, nil, next
		}
		names = append(names, hdr.Name)
		if hdr.Typeflag == tar.TypeReg {
			modes[hdr.Name] = hdr.FileInfo().Mode().Perm()
		}
	}
	return names, modes, nil
}

// TestStoreOfflineRemoveSiblingArchives 历史归档清理：仅保留当前落盘名
func TestStoreOfflineRemoveSiblingArchives(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{storeOfflineDockerArchiveName, storeOfflineDockerArchiveGzName, storeOfflineBinaryArchiveName} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o640); err != nil {
			t.Fatalf(`建文件失败: %v`, err)
		}
	}
	storeOfflineRemoveSiblingArchives(dir, storeOfflineDockerArchiveGzName)
	for _, name := range []string{storeOfflineDockerArchiveName, storeOfflineBinaryArchiveName} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf(`历史归档 %s 应被清理`, name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, storeOfflineDockerArchiveGzName)); err != nil {
		t.Errorf(`当前归档不应被清理: %v`, err)
	}
}

// TestStoreExportSpecStaleEnvImageTag 历史安装的 .env 没有 STORE_IMAGE_TAG：
// 导出时用 CHANNEL_IMAGE 的实际 tag 补齐，镜像地址不会渲染成空 tag
func TestStoreExportSpecStaleEnvImageTag(t *testing.T) {
	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, `.env`),
		[]byte(`CHANNEL_IMAGE=registry.example.com/demo:1.4.2`), 0o600); err != nil {
		t.Fatalf(`写入 .env 失败: %v`, err)
	}
	source := `
ident   = "demo-app"
version = "1.4.2"
type    = "docker"
compose = """
services:
  demo:
    image: ${CHANNEL_IMAGE}
"""
[[channels]]
name    = "stable"
image   = "registry.example.com/demo:${STORE_IMAGE_TAG}"
default = true
`
	spec, err := ParseStoreApp([]byte(source))
	if err != nil {
		t.Fatalf(`解析源描述失败: %v`, err)
	}
	exported := (&StoreService{}).exportSpec(&storeExportSource{
		spec: spec, typ: StoreTypeDocker, version: `1.4.2`, workDir: workDir,
	})
	if got := exported.Channels[0].Image; strings.Compare(got, `registry.example.com/demo:1.4.2`) != 0 {
		t.Fatalf(`缺 STORE_IMAGE_TAG 时应按 CHANNEL_IMAGE 的 tag 补齐，实际：%s`, got)
	}
}

// TestStoreExportConfigEndToEnd 端到端：建库建记录后导出配置文件，
// 校验文件名规范、导出注释头与解析回读（binary 类型，不依赖 docker）
