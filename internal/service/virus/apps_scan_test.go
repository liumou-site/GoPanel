// apps_scan_test.go 应用安装目录磁盘枚举与重装兜底定位。
package virus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// appDirSpec 测试造目录的参数。
type appDirSpec struct {
	root   string // 商店根目录
	repo   string // 仓库目录段
	ident  string // 应用标识（目录名）
	marker string // 标记文件名（空表示只建目录不写标记）
}

// mkAppDir 造一个带标记文件的应用目录。
func mkAppDir(t *testing.T, spec appDirSpec) string {
	t.Helper()
	dir := filepath.Join(spec.root, spec.repo, spec.ident)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if strings.Compare(spec.marker, ``) != 0 {
		if err := os.WriteFile(filepath.Join(dir, spec.marker), []byte(`test`), 0o600); err != nil {
			t.Fatalf("写标记失败: %v", err)
		}
	}
	return dir
}

// TestAppInstallDirsUnder 磁盘枚举：只收带标记的应用目录，
// 排除无标记目录（离线包缓存 / 空目录）与 clamav 引擎应用。
func TestAppInstallDirsUnder(t *testing.T) {
	root := t.TempDir()
	mkAppDir(t, appDirSpec{root: root, repo: `some-repo`, ident: `webapp`, marker: `compose.yaml`})
	mkAppDir(t, appDirSpec{root: root, repo: `local`, ident: `dns-go`, marker: `.env`})
	mkAppDir(t, appDirSpec{root: root, repo: `some-repo`, ident: `no-marker`})
	mkAppDir(t, appDirSpec{root: root, repo: `offline`, ident: `packages`})
	mkAppDir(t, appDirSpec{root: root, repo: `some-repo`, ident: `clamav`, marker: `compose.yaml`})
	if err := os.WriteFile(filepath.Join(root, `stray-file`), []byte(`x`), 0o600); err != nil {
		t.Fatalf("写杂项文件失败: %v", err)
	}

	got := appInstallDirsUnder(root)
	if len(got) != 2 {
		t.Fatalf("应枚举出 2 个应用目录, got %d: %v", len(got), got)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{`webapp`, `dns-go`} {
		if !strings.Contains(joined, want) {
			t.Errorf("结果应包含 %s: %v", want, got)
		}
	}
	for _, absent := range []string{`no-marker`, `packages`, `clamav`} {
		if strings.Contains(joined, absent) {
			t.Errorf("结果不应包含 %s: %v", absent, got)
		}
	}
	for _, dir := range got {
		if !filepath.IsAbs(dir) {
			t.Errorf("应返回绝对路径: %s", dir)
		}
	}
}

// TestDetectClamAppFromDisk 重装兜底：无安装记录时从磁盘定位 clamav
// 应用目录并解析 .env 变量；目录不存在时返回 nil。
func TestDetectClamAppFromDisk(t *testing.T) {
	t.Chdir(t.TempDir())
	if got := detectClamAppFromDisk(); got != nil {
		t.Fatalf("无应用目录时应返回 nil, got %+v", got)
	}

	dir := mkAppDir(t, appDirSpec{
		root:  filepath.Join(`data`, `store`),
		repo:  `cnb.cool_liumou_site_panel_panelstore`,
		ident: StoreAppIdent,
	})
	env := "CLAMD_PORT=13310\nIMAGE_TAG=latest\n"
	if err := os.WriteFile(filepath.Join(dir, `.env`), []byte(env), 0o600); err != nil {
		t.Fatalf("写 .env 失败: %v", err)
	}
	got := detectClamAppFromDisk()
	if got == nil {
		t.Fatal("应从磁盘定位到 clamav 应用")
	}
	if !filepath.IsAbs(got.WorkDir) {
		t.Errorf("WorkDir 应为绝对路径: %s", got.WorkDir)
	}
	if port := got.Vars[`CLAMD_PORT`]; strings.Compare(port, `13310`) != 0 {
		t.Errorf("CLAMD_PORT = %q, want 13310", port)
	}
}
