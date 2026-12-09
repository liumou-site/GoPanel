// roots_test.go 多白名单目录：附加根注入、绝对路径解析、Locate 形态与列表透传。
package file

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// setupMultiRoot 主根与附加白名单目录各一个（附加目录内预置 app 子目录）。
func setupMultiRoot(t *testing.T) (svc *Service, mainRoot, extraRoot string) {
	t.Helper()
	base := t.TempDir()
	mainRoot = filepath.Join(base, `main`)
	extraRoot = filepath.Join(base, `data`, `store`)
	for _, dir := range []string{mainRoot, filepath.Join(extraRoot, `app`)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("准备目录失败: %v", err)
		}
	}
	Configure(mainRoot)
	SetExtraRoots(extraRoot)
	t.Cleanup(func() {
		SetExtraRoots()
		Configure(``)
	})
	return New(), mainRoot, extraRoot
}

// 附加根去重与主根重复忽略；Roots 返回主根在前。
func TestSetExtraRoots(t *testing.T) {
	main := t.TempDir()
	extra := t.TempDir()
	Configure(main)
	SetExtraRoots(main, extra, extra, ``, `relative`)
	t.Cleanup(func() { SetExtraRoots() })
	roots := Roots()
	if len(roots) != 3 {
		t.Fatalf("Roots() = %v（%d 项）, want 主根 + 附加 + 相对转绝对 共 3 项", roots, len(roots))
	}
	if strings.Compare(roots[0], filepath.Clean(main)) != 0 {
		t.Errorf("主根应在前: %v", roots)
	}
	if len(ExtraRoots()) != 2 {
		t.Errorf("ExtraRoots() = %v, want 2 项", ExtraRoots())
	}
}

// 绝对路径落在主根或附加根内时可解析；之外拒绝。
func TestResolveAbsPath(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 绝对路径与符号链接语义（目标环境 Linux），Windows 下跳过")
	}
	svc, mainRoot, extraRoot := setupMultiRoot(t)
	// 主根内（相对形态语义不变）
	if abs, err := svc.Resolve(`app`); err != nil || strings.Compare(abs, ``) == 0 {
		t.Fatalf("相对路径解析失败: %v", err)
	}
	// 附加根内绝对路径
	if abs, err := svc.Resolve(filepath.Join(extraRoot, `app`)); err != nil || strings.Compare(abs, ``) == 0 {
		t.Fatalf("附加根内绝对路径应可解析: %v", err)
	}
	// 边界外绝对路径
	if _, err := svc.Resolve(t.TempDir()); err == nil {
		t.Fatal("白名单之外的绝对路径应被拒绝")
	}
	// 附加根内 ../ 逃逸拒绝
	if _, err := svc.Resolve(filepath.Join(extraRoot, `..`, `escape`)); err == nil {
		t.Fatal("附加根内 ../ 逃逸应被拒绝")
	}
	_ = mainRoot
}

// Locate：主根内返回相对路径；附加根内返回绝对路径；外部报错。
func TestLocateMultiRoot(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 绝对路径与符号链接语义（目标环境 Linux），Windows 下跳过")
	}
	svc, _, extraRoot := setupMultiRoot(t)
	inMain := filepath.Join(Root(), `cfg`)
	if rel, err := svc.Locate(inMain); err != nil || strings.Compare(rel, `cfg`) != 0 {
		t.Fatalf("主根内应返回相对路径: rel=%q err=%v", rel, err)
	}
	inExtra := filepath.Join(extraRoot, `app`)
	if got, err := svc.Locate(inExtra); err != nil || strings.Compare(got, inExtra) != 0 {
		t.Fatalf("附加根内应返回绝对路径: got=%q want=%q err=%v", got, inExtra, err)
	}
	if _, err := svc.Locate(t.TempDir()); err == nil {
		t.Fatal("白名单之外应报错")
	}
	// Locate 结果可直接被 Resolve 接受（跳转闭环）
	abs, err := svc.Locate(inExtra)
	if err != nil {
		t.Fatalf("Locate 失败: %v", err)
	}
	if _, err := svc.Resolve(abs); err != nil {
		t.Fatalf("Locate 结果应可被 Resolve 接受: %v", err)
	}
}

// 列表对附加根内目录的浏览：path / parent / 条目路径保持绝对形态。
func TestListAbsPathShape(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 绝对路径与符号链接语义（目标环境 Linux），Windows 下跳过")
	}
	svc, _, extraRoot := setupMultiRoot(t)
	appDir := filepath.Join(extraRoot, `app`)
	if err := os.WriteFile(filepath.Join(appDir, `compose.yaml`), []byte(`services: {}`), 0o644); err != nil {
		t.Fatalf("准备文件失败: %v", err)
	}
	view, err := svc.List(filedata.ListParams{Path: appDir})
	if err != nil {
		t.Fatalf("浏览附加根内目录失败: %v", err)
	}
	if strings.Compare(view.Path, appDir) != 0 {
		t.Errorf("view.Path = %q, want 绝对形态 %q", view.Path, appDir)
	}
	if strings.Compare(view.Parent, extraRoot) != 0 {
		t.Errorf("view.Parent = %q, want %q", view.Parent, extraRoot)
	}
	if len(view.Entries) != 1 || strings.Compare(view.Entries[0].Path, filedata.JoinPath(appDir, `compose.yaml`)) != 0 {
		t.Errorf("条目路径应保持绝对形态: %+v", view.Entries)
	}
}

// 写保护对绝对路径同样生效（配置文件保护不受根形态影响）。
func TestResolveForWriteAbsPath(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("依赖 POSIX 绝对路径与符号链接语义（目标环境 Linux），Windows 下跳过")
	}
	base := t.TempDir()
	mainRoot := filepath.Join(base, `main`)
	extraRoot := filepath.Join(base, `data`)
	for _, dir := range []string{mainRoot, extraRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("准备目录失败: %v", err)
		}
	}
	Configure(mainRoot)
	SetExtraRoots(extraRoot)
	t.Cleanup(func() {
		SetExtraRoots()
		Configure(``)
		ProtectFile(``)
	})
	svc := New()
	// 白名单之外的绝对路径：边界拒绝（双保险第一层）
	if _, err := svc.ResolveForWrite(filepath.Join(base, `outside.toml`)); err == nil {
		t.Fatal("白名单之外的绝对路径写操作应被拒绝")
	}
	// 配置文件位于附加根内：保护层拦截并引导 shell 修改
	cfgPath := filepath.Join(extraRoot, `config.toml`)
	if err := os.WriteFile(cfgPath, []byte(`[server]`), 0o644); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	ProtectFile(cfgPath)
	if _, err := svc.ResolveForWrite(cfgPath); err == nil || !strings.Contains(err.Error(), `shell`) {
		t.Fatalf("附加根内配置文件写操作应被写保护拦截并引导 shell: %v", err)
	}
	// 附加根内的普通文件不受保护拦截
	if _, err := svc.ResolveForWrite(filepath.Join(extraRoot, `app.yaml`)); err != nil {
		t.Fatalf("附加根内普通文件写操作不应被拦截: %v", err)
	}
}
