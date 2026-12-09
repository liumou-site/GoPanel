// archive_test.go 归档往返、路径穿越拒绝与排除规则测试。
package backup

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
)

// 名称白名单校验（当前仅测试覆盖生产代码的命名约束，故定义在测试侧，
// 避免在生产包里留下无调用方的死代码）。
var safeNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func safeName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > 128 || strings.Contains(name, `..`) {
		return false
	}
	return safeNameRE.MatchString(name)
}

// TestTarGzRoundTrip 目录打包 → 解包内容一致。
func TestTarGzRoundTrip(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, `a.txt`), []byte(`hello`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, `sub`), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, `sub`, `b.txt`), []byte(`world`), 0o600); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(t.TempDir(), `out.tar.gz`)
	if _, err := tarGzDir(src, pkg); err != nil {
		t.Fatalf("打包失败: %v", err)
	}
	dst := t.TempDir()
	if err := untarGz(pkg, dst); err != nil {
		t.Fatalf("解包失败: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dst, `a.txt`)) // #nosec G304 -- 测试临时目录
	if err != nil || strings.Compare(string(data), `hello`) != 0 {
		t.Fatalf("a.txt 内容不符: %q %v", data, err)
	}
	data, err = os.ReadFile(filepath.Join(dst, `sub`, `b.txt`)) // #nosec G304 -- 同上
	if err != nil || strings.Compare(string(data), `world`) != 0 {
		t.Fatalf("sub/b.txt 内容不符: %q %v", data, err)
	}
}

// writeTarEntryHeader 手工写一个含指定条目的 tar.gz（构造恶意包用）。
// hdr 决定条目名 / 类型 / 链接目标，body 仅在普通文件时有内容。
func writeTarEntryHeader(t *testing.T, pkg string, hdr tar.Header, body string) {
	t.Helper()
	f, err := os.Create(pkg) // #nosec G304 -- 测试临时目录
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	hdr.Mode = 0o600
	hdr.Size = int64(len(body))
	if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
		hdr.Size = 0
	}
	if err = tw.WriteHeader(&hdr); err != nil {
		t.Fatal(err)
	}
	if hdr.Size > 0 {
		if _, err = tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err = tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err = gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestUntarRejectTraversal 解包拒绝绝对路径、.. 穿越与反斜杠变体。
func TestUntarRejectTraversal(t *testing.T) {
	cases := []struct{ name, entry string }{
		{`父目录穿越`, `../evil.txt`},
		{`绝对路径`, `/abs/evil.txt`},
		{`反斜杠变体`, `..\\..\\evil.txt`},
		{`中间穿越`, `sub/../../evil.txt`},
	}
	for _, c := range cases {
		pkg := filepath.Join(t.TempDir(), `evil.tar.gz`)
		writeTarEntryHeader(t, pkg, tar.Header{Name: c.entry, Typeflag: tar.TypeReg}, `pwn`)
		dst := t.TempDir()
		if err := untarGz(pkg, dst); err == nil {
			t.Errorf("%s（%q）应被拒绝解包", c.name, c.entry)
		}
		if _, err := os.Stat(filepath.Join(dst, `evil.txt`)); err == nil {
			t.Errorf("%s（%q）解包后落到了目标目录内", c.name, c.entry)
		}
	}
}

// TestUntarRejectSymlinkEscape 符号链接条目指向目录外部（含随后写入）必须拒绝。
func TestUntarRejectSymlinkEscape(t *testing.T) {
	dst := t.TempDir()
	pkg := filepath.Join(t.TempDir(), `link.tar.gz`)
	writeTarEntryHeader(t, pkg, tar.Header{Name: `link`, Typeflag: tar.TypeSymlink, Linkname: `/etc`}, ``)
	if err := untarGz(pkg, dst); err == nil {
		t.Error(`指向 /etc 的符号链接条目应被拒绝`)
	}
	pkg2 := filepath.Join(t.TempDir(), `link2.tar.gz`)
	writeTarEntryHeader(t, pkg2, tar.Header{Name: `sub/link`, Typeflag: tar.TypeSymlink, Linkname: `../../outside`}, ``)
	if err := untarGz(pkg2, dst); err == nil {
		t.Error(`相对逃逸的符号链接条目应被拒绝`)
	}
}

// TestUntarAcceptInnerSymlink 目录内的相对链接照常还原。
func TestUntarAcceptInnerSymlink(t *testing.T) {
	dst := t.TempDir()
	pkg := filepath.Join(t.TempDir(), `ok.tar.gz`)
	writeTarEntryHeader(t, pkg, tar.Header{Name: `sub/link`, Typeflag: tar.TypeSymlink, Linkname: `../target`}, ``)
	if err := untarGz(pkg, dst); err != nil {
		t.Fatalf(`目录内相对链接应允许还原: %v`, err)
	}
}

// TestExcludedRel 排除规则的前缀段匹配。
func TestExcludedRel(t *testing.T) {
	cases := []struct {
		rel      string
		excludes []string
		want     bool
	}{
		{`logs/app.log`, []string{`logs`}, true},
		{`logs`, []string{`logs`}, true},
		{`logsx/app.log`, []string{`logs`}, false},
		{`data/sub/file`, []string{`data/sub`}, true},
		{`app.txt`, []string{`logs`}, false},
	}
	for _, c := range cases {
		if got := excludedRel(filepath.FromSlash(c.rel), c.excludes); got != c.want {
			t.Errorf("excludedRel(%q, %v) = %v, want %v", c.rel, c.excludes, got, c.want)
		}
	}
}

// TestSafeName 名称白名单校验。
func TestSafeName(t *testing.T) {
	for _, name := range []string{`redis`, `my_app-1.0`, `a.txt`} {
		if !safeName(name) {
			t.Errorf("safeName(%q) 应为 true", name)
		}
	}
	for _, name := range []string{``, `..`, `a..b`, `a/b`, `a b`, strings.Repeat(`x`, 129)} {
		if safeName(name) {
			t.Errorf("safeName(%q) 应为 false", name)
		}
	}
}

// TestParseAppEnv env 文本解析。
func TestParseAppEnv(t *testing.T) {
	vars := parseAppEnv("# 注释\nDB_HOST=127.0.0.1\nDB_PORT=3306\nQUOTED=\"v\"\n\nBAD_LINE\n")
	if strings.Compare(vars[`DB_HOST`], `127.0.0.1`) != 0 || strings.Compare(vars[`DB_PORT`], `3306`) != 0 || strings.Compare(vars[`QUOTED`], `v`) != 0 {
		t.Errorf("解析结果不符: %v", vars)
	}
}

// TestIsRemoteDBHost 主机判断。
func TestIsRemoteDBHost(t *testing.T) {
	for _, h := range []string{``, `127.0.0.1`, `localhost`, `host.docker.internal`} {
		if isRemoteDBHost(h) {
			t.Errorf("isRemoteDBHost(%q) 应为 false", h)
		}
	}
	if !isRemoteDBHost(`10.0.0.5`) {
		t.Error(`远程地址应返回 true`)
	}
}

// TestParseDirExcludes 排除规则清洗。
func TestParseDirExcludes(t *testing.T) {
	if got := parseDirExcludes(` logs , /abs , ../up ,data/cache `); len(got) != 2 {
		t.Errorf("应仅保留 2 条合法规则: %v", got)
	}
	if parseDirExcludes(``) != nil {
		t.Error(`空规则应返回 nil`)
	}
}

// TestMaskKey 掩码输出。
func TestMaskKey(t *testing.T) {
	if got := backupdata.MaskKey(`AKIA12345678`); strings.Compare(got, `****5678`) != 0 {
		t.Errorf("MaskKey 输出不符: %q", got)
	}
	if strings.Compare(backupdata.MaskKey(``), ``) != 0 || strings.Compare(backupdata.MaskKey(`abc`), `****`) != 0 {
		t.Error(`空值 / 短值掩码不符`)
	}
}

// TestUntarClampsWorldWritableMode 历史归档里的 0666/0777 文件还原时必须收紧，
// 不能把 group/other 可写权限带回宿主机。
func TestUntarClampsWorldWritableMode(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), `mode.tar.gz`)
	f, err := os.Create(pkg) // #nosec G304 -- 测试临时目录
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte(`secret`)
	hdr := &tar.Header{Name: `secret.txt`, Typeflag: tar.TypeReg, Mode: 0o777, Size: int64(len(body))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := untarGz(pkg, dst); err != nil {
		t.Fatalf(`解包失败: %v`, err)
	}
	st, err := os.Stat(filepath.Join(dst, `secret.txt`))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o022 != 0 {
		t.Fatalf(`还原文件不应保留 group/other 可写位: %o`, st.Mode().Perm())
	}
}
