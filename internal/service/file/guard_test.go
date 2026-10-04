// guard_test.go 文件管理写保护与符号链接边界。
//
// 通过 Configure / ProtectFile 注入隔离的临时根目录与受保护配置文件，
// 覆盖：默认根目录优先级、软链逃逸、配置文件直写 / 软链写 / 子树连带拦截。
package file

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupGuard 初始化「根目录 = 配置目录 + 受保护 config.toml」的隔离环境。
func setupGuard(t *testing.T) (svc *Service, root, cfgPath string) {
	t.Helper()
	dir := t.TempDir()
	cfgPath = filepath.Join(dir, `config.toml`)
	if err := os.WriteFile(cfgPath, []byte(`[server]`), 0o644); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}
	Configure(``, dir)
	ProtectFile(cfgPath)
	t.Cleanup(func() {
		ProtectFile(``)
		Configure(``, ``)
	})
	return New(), dir, cfgPath
}

// 根目录优先级：环境变量 > 配置注入的显式值 > 站点中间件目录（懒解析）> 面板配置目录 > 工作目录。
func TestRootPriority(t *testing.T) {
	fallback := t.TempDir()
	explicit := t.TempDir()
	Configure(explicit, fallback)
	if got := Root(); got != filepath.Clean(explicit) {
		t.Errorf("显式配置未生效: Root() = %q", got)
	}
	t.Setenv(EnvRoot, fallback)
	ResetRoot()
	if got := Root(); got != filepath.Clean(fallback) {
		t.Errorf("环境变量未优先: Root() = %q", got)
	}
}

// 未配置显式根目录时优先取站点中间件配置目录（provider 命中），
// provider 返回空串时回退面板配置目录。
func TestRootProviderPriority(t *testing.T) {
	fallback := t.TempDir()
	middlewareDir := t.TempDir()
	Configure(``, fallback)
	SetDefaultRootProvider(func() string { return middlewareDir })
	t.Cleanup(func() { SetDefaultRootProvider(nil) })
	ResetRoot()
	if got := Root(); got != filepath.Clean(middlewareDir) {
		t.Errorf("中间件目录未优先: Root() = %q, want %q", got, filepath.Clean(middlewareDir))
	}
	SetDefaultRootProvider(func() string { return `` })
	ResetRoot()
	if got := Root(); got != filepath.Clean(fallback) {
		t.Errorf("provider 为空时应回退面板配置目录: Root() = %q, want %q", got, filepath.Clean(fallback))
	}
}

func TestResolveForWriteBlocksProtectedConfig(t *testing.T) {
	svc, _, cfgPath := setupGuard(t)
	// 直写配置文件被拒
	if _, err := svc.ResolveForWrite(`config.toml`); err == nil {
		t.Fatal("直写受保护配置文件应被拒绝")
	}
	// 同名文件位于子目录时不受影响（不是同一文件）
	if err := os.MkdirAll(filepath.Join(filepath.Dir(cfgPath), `sub`), 0o755); err != nil {
		t.Fatalf("准备子目录失败: %v", err)
	}
	if _, err := svc.ResolveForWrite(`sub/config.toml`); err != nil {
		t.Fatalf("子目录同名文件不应被拦截: %v", err)
	}
	// 读取配置文件允许（浏览 / 查看不受限）
	if abs, err := svc.Resolve(`config.toml`); err != nil || abs != cfgPath {
		t.Fatalf("读取受保护文件不应被拦截: abs = %q, err = %v", abs, err)
	}
}

// 经符号链接指向配置文件的写路径同样拦截（软链写保护）。
func TestResolveForWriteBlocksSymlinkToConfig(t *testing.T) {
	svc, root, _ := setupGuard(t)
	link := filepath.Join(root, `link.toml`)
	if err := os.Symlink(`config.toml`, link); err != nil {
		t.Fatalf("创建符号链接失败: %v", err)
	}
	if _, err := svc.ResolveForWrite(`link.toml`); err == nil {
		t.Fatal("经符号链接写配置文件应被拒绝")
	}
}

// 删除 / 重命名 / 递归 chmod 作用于配置文件所在目录时连带拦截（子树保护）。
func TestCheckProtectedWriteBlocksSubtree(t *testing.T) {
	svc, root, _ := setupGuard(t)
	if err := checkProtectedWrite(root); err == nil {
		t.Fatal("对包含配置文件的目录做写操作应被拒绝")
	}
	// 其他目录不受影响
	other := filepath.Join(root, `other`)
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	if err := checkProtectedWrite(other); err != nil {
		t.Fatalf("不含配置文件的目录不应被拦截: %v", err)
	}
	if _, err := svc.ResolveForWrite(`other`); err != nil {
		t.Fatalf("普通目录写操作不应被拦截: %v", err)
	}
}

// 根目录内的符号链接指向边界外时拒绝（跨路径访问含软链逃逸）。
func TestResolveBlocksSymlinkEscape(t *testing.T) {
	svc, root, _ := setupGuard(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, `secret.txt`)
	if err := os.WriteFile(secret, []byte(`x`), 0o644); err != nil {
		t.Fatalf("准备外部文件失败: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, `escape`)); err != nil {
		t.Fatalf("创建符号链接失败: %v", err)
	}
	if _, err := svc.Resolve(`escape/secret.txt`); err == nil {
		t.Fatal("经符号链接访问边界外路径应被拒绝")
	}
}

// 解压归档覆盖受保护配置文件时逐条目拦截。
// 受保护文件位于根目录下的 etc/ 子目录（扩大根目录后的真实场景：
// 根为 / 时配置目录 /etc/gopanel 即处于根目录子树内）。
func TestExtractBlockedOverProtectedConfig(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, `etc`)
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	cfgPath := filepath.Join(cfgDir, `config.toml`)
	if err := os.WriteFile(cfgPath, []byte(`[server]`), 0o644); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}
	Configure(``, dir)
	ProtectFile(cfgPath)
	t.Cleanup(func() {
		ProtectFile(``)
		Configure(``, ``)
	})
	svc := New()
	zipPath := filepath.Join(dir, `evil.zip`)
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("创建归档失败: %v", err)
	}
	zw := zip.NewWriter(f)
	entry, err := zw.Create(`config.toml`)
	if err != nil {
		t.Fatalf("创建归档条目失败: %v", err)
	}
	if _, err := entry.Write([]byte(`hacked`)); err != nil {
		t.Fatalf("写入归档条目失败: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("关闭归档失败: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("关闭文件失败: %v", err)
	}
	if _, err := svc.Extract(`evil.zip`, `etc`); err == nil {
		t.Fatal("解压覆盖受保护配置文件应被拒绝")
	} else if !strings.Contains(err.Error(), `宿主机 shell`) {
		t.Errorf("拒绝提示应引导到 shell 修改: %v", err)
	}
	// 解压到不覆盖配置文件的目录不受影响
	if _, err := svc.Extract(`evil.zip`, `unpacked`); err != nil {
		t.Fatalf("解压到普通目录不应被拦截: %v", err)
	}
}
