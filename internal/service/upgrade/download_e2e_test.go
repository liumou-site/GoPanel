package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestEndToEndDownload 端到端：模拟 Release 目录（.tar.gz + SHA256SUMS），
// 走 download() 全流程，断言落盘的是解压后的裸 ELF 且摘要正确。
func TestEndToEndDownload(t *testing.T) {
	if strings.Compare(runtime.GOOS, "windows") == 0 {
		t.Skip("Windows 无可执行权限位语义（目标环境 Linux），Windows 下跳过")
	}
	dir := t.TempDir()
	// 构造合法 ELF 裸二进制
	elf := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x41}, minBinarySize)...)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: `GoPanel-linux-amd64`, Mode: 0o755, Size: int64(len(elf)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(elf)
	_ = tw.Close()
	_ = gz.Close()
	pkg := buf.Bytes()
	sum := sha256.Sum256(pkg)
	sums := hex.EncodeToString(sum[:]) + "  GoPanel-linux-amd64.tar.gz\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/SHA256SUMS`) {
			_, _ = w.Write([]byte(sums))
			return
		}
		_, _ = w.Write(pkg)
	}))
	defer srv.Close()

	svc := &Service{}
	svc.cfg = Config{GOOS: `linux`, GOARCH: `amd64`}
	target := filepath.Join(dir, pendingFileName)
	result, err := svc.download(srv.URL+`/download/v5.4.0/GoPanel-linux-amd64.tar.gz`, target)
	if err != nil {
		t.Fatalf("端到端下载失败: %v", err)
	}
	got, _ := os.ReadFile(target)
	if !bytes.Equal(got, elf) {
		t.Fatalf("落盘内容应为解压后的裸 ELF（len got=%d want=%d）", len(got), len(elf))
	}
	if strings.Compare(result.Version, `5.4.0`) != 0 {
		t.Fatalf("版本号应为 5.4.0, got %q", result.Version)
	}
	if result.Size != int64(len(elf)) {
		t.Fatalf("Size 应为裸二进制体积 %d, got %d", len(elf), result.Size)
	}
	if strings.Compare(result.SHA256, sha256File(target)) != 0 {
		t.Fatal("SHA256 应为落盘裸二进制的摘要")
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatal("落盘文件应可执行")
	}
	// 临时文件应已清理
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), `.tmp`) {
			t.Fatalf("残留临时文件: %s", e.Name())
		}
	}
}

// TestEndToEndDownloadRejectsBadChecksum 校验和对不上时必须拒绝，且不落盘
func TestEndToEndDownloadRejectsBadChecksum(t *testing.T) {
	dir := t.TempDir()
	elf := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x41}, minBinarySize)...)
	pkg := makePackage(t, `GoPanel-linux-amd64`, elf)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/SHA256SUMS`) {
			_, _ = w.Write([]byte(strings.Repeat(`ab`, 32) + "  GoPanel-linux-amd64.tar.gz\n"))
			return
		}
		_, _ = w.Write(pkg)
	}))
	defer srv.Close()
	svc := &Service{}
	svc.cfg = Config{GOOS: `linux`, GOARCH: `amd64`}
	target := filepath.Join(dir, pendingFileName)
	_, err := svc.download(srv.URL+`/download/v5.4.0/GoPanel-linux-amd64.tar.gz`, target)
	if err == nil || !strings.Contains(err.Error(), `校验和不匹配`) {
		t.Fatalf("校验和不匹配应拒绝, got %v", err)
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Fatal("拒绝时不应落盘")
	}
}

// TestEndToEndDownloadRejectsBareBinary 旧格式的裸二进制附件必须被拒绝
// （ISSUE #238：面板内升级不再兼容压缩之前的发布形态）
func TestEndToEndDownloadRejectsBareBinary(t *testing.T) {
	dir := t.TempDir()
	elf := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x41}, minBinarySize)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/SHA256SUMS`) {
			http.NotFound(w, r) // 旧格式发布没有汇总校验和
			return
		}
		_, _ = w.Write(elf) // 旧格式：附件是裸二进制
	}))
	defer srv.Close()
	svc := &Service{}
	svc.cfg = Config{GOOS: `linux`, GOARCH: `amd64`}
	target := filepath.Join(dir, pendingFileName)
	_, err := svc.download(srv.URL+`/download/v5.4.0/GoPanel-linux-amd64`, target)
	if err == nil || !strings.Contains(err.Error(), `.tar.gz`) {
		t.Fatalf("裸二进制附件应被拒绝, got %v", err)
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Fatal("拒绝时不应落盘")
	}
}

// makePackage 打出 dir 内单文件的 tar.gz 字节流
func makePackage(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestEnsureDownloadableAllowsOwnGeneratedURL 自己生成的下载地址必须过得了自己的准入校验。
//
// 回归（ISSUE #268）：配了代理前缀后，生成端拼的是「代理前缀 + 完整目标地址」，
// 而准入校验拿「代理前缀 + 发布来源前缀」去比 —— 来源前缀与代理来源前缀不匹配，
// 自家生成的地址当场被判「不在允许的发布来源内」，下载按钮必然 400。
func TestEnsureDownloadableAllowsOwnGeneratedURL(t *testing.T) {
	cases := []struct {
		name         string
		downloadBase string
		proxy        string
	}{
		{name: `默认来源`, proxy: ``},
		{name: `默认来源 + 代理`, proxy: `https://gh-proxy.example.com`},
		{name: `自定义来源`, downloadBase: `https://mirror.example.com/gopanel`},
		{name: `自定义来源 + 代理`, downloadBase: `https://mirror.example.com/gopanel`, proxy: `https://gh-proxy.example.com`},
		{name: `代理前缀带尾斜杠`, proxy: `https://gh-proxy.example.com/`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &Service{}
			svc.cfg = Config{
				RepoSlug:     `liumou178/GoPanel`,
				WebHost:      `https://cnb.cool`,
				DownloadBase: c.downloadBase,
				Proxy:        c.proxy,
				GOOS:         `linux`,
				GOARCH:       `amd64`,
			}
			asset := `GoPanel-linux-amd64.tar.gz`
			for _, url := range []string{svc.assetURL(`5.4.1`, asset), svc.devDownloadURL(asset)} {
				if err := svc.ensureDownloadable(url); err != nil {
					t.Fatalf("自己生成的地址应被允许（%s）: %v", url, err)
				}
			}
		})
	}
}

// TestGeneratedDownloadURLHasNoDoubleSlash 生成的下载地址不得含双斜杠路径。
//
// 回归（2026-10-01 线上）：默认前缀曾取 DownloadURL("", "") 得到
// `.../releases/download//`，接上标签后拼出 `download//dev/...`，
// CNB 对双斜杠路径直接返回 HTTP 400，面板在线下载全部失败
// （浏览器手动访问正确地址不受影响）。
func TestGeneratedDownloadURLHasNoDoubleSlash(t *testing.T) {
	cases := []struct {
		name         string
		downloadBase string
	}{
		{name: `默认来源`},
		{name: `自定义来源`, downloadBase: `https://mirror.example.com/gopanel`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &Service{}
			svc.cfg = Config{
				RepoSlug:     `liumou178/GoPanel`,
				WebHost:      `https://cnb.cool`,
				DownloadBase: c.downloadBase,
				GOOS:         `linux`,
				GOARCH:       `amd64`,
			}
			asset := `GoPanel-linux-amd64.tar.gz`
			wantPrefix := c.downloadBase
			if strings.Compare(wantPrefix, ``) == 0 {
				wantPrefix = `https://cnb.cool/liumou178/GoPanel/-/releases/download`
			}
			for _, tc := range []struct{ label, url, want string }{
				{`稳定通道`, svc.assetURL(`5.4.1`, asset), wantPrefix + `/v5.4.1/` + asset},
				{`开发通道`, svc.devDownloadURL(asset), wantPrefix + `/dev/` + asset},
			} {
				path := strings.TrimPrefix(tc.url, `https://`)
				if strings.Contains(path, `//`) {
					t.Fatalf("%s地址不得含双斜杠: %s", tc.label, tc.url)
				}
				if strings.Compare(tc.url, tc.want) != 0 {
					t.Fatalf("%s地址应为 %s，实际 %s", tc.label, tc.want, tc.url)
				}
			}
		})
	}
}

// TestEnsureDownloadableStillRejectsForeignHost 放行自有地址不等于放行任意地址
func TestEnsureDownloadableStillRejectsForeignHost(t *testing.T) {
	svc := &Service{}
	svc.cfg = Config{
		RepoSlug: `liumou178/GoPanel`,
		WebHost:  `https://cnb.cool`,
		Proxy:    `https://gh-proxy.example.com`,
		GOOS:     `linux`,
		GOARCH:   `amd64`,
	}
	for _, url := range []string{
		`https://evil.example.com/GoPanel-linux-amd64.tar.gz`,
		// 代理前缀相同但目标指向别处：不能因为「前缀是自家代理」就放行
		`https://gh-proxy.example.com/https://evil.example.com/GoPanel-linux-amd64.tar.gz`,
		// 字符串前缀相同但主机不同（SEC-05）：前缀匹配会被 `域名.evil.tld` 绕过
		`https://cnb.cool.evil.example.com/liumou178/GoPanel/-/releases/download/v5.4.1/GoPanel-linux-amd64.tar.gz`,
		// userinfo 伪装主机
		`https://cnb.cool@evil.example.com/liumou178/GoPanel/-/releases/download/v5.4.1/GoPanel-linux-amd64.tar.gz`,
		// 路径前缀未以 / 结尾的边界绕过
		`https://cnb.cool/liumou178/GoPanel/-/releases/download-evil/v5.4.1/GoPanel-linux-amd64.tar.gz`,
	} {
		if err := svc.ensureDownloadable(url); err == nil {
			t.Fatalf("非发布来源地址应被拒绝: %s", url)
		}
	}
}
