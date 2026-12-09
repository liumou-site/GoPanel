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
	"strings"
	"testing"
)

// 压缩包口径（ISSUE #238）：附件名为 .tar.gz、包内是与附件同名的裸二进制、
// 校验和来自汇总 SHA256SUMS。

func TestPackageNameMatchesAssetName(t *testing.T) {
	cases := map[string]string{
		"amd64": "GoPanel-linux-amd64.tar.gz",
		"arm64": "GoPanel-linux-arm64.tar.gz",
		"arm":   "GoPanel-linux-arm-softfloat.tar.gz",
	}
	for arch, want := range cases {
		// 附件名 = 裸二进制名 + .tar.gz，保证「包内同名」约定
		if got := AssetName("linux", arch); strings.Compare(got, want) != 0 {
			t.Errorf("AssetName(linux, %s) = %q, 期望 %q", arch, got, want)
		}
		if got := BinaryName("linux", arch) + packageSuffix; strings.Compare(got, AssetName("linux", arch)) != 0 {
			t.Errorf("AssetName 应与裸二进制名同源: %q", got)
		}
	}
}

// makeTarGz 生成一个含单个普通文件的 .tar.gz
func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestIsGzip(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "a.tar.gz")
	if err := os.WriteFile(pkg, makeTarGz(t, "a", []byte("x")), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isGzip(pkg) {
		t.Fatal("gzip 内容应被识别")
	}
	elf := filepath.Join(dir, "elf")
	if err := os.WriteFile(elf, []byte{0x7f, 'E', 'L', 'F'}, 0o755); err != nil {
		t.Fatal(err)
	}
	if isGzip(elf) {
		t.Fatal("ELF 不应被识别为 gzip")
	}
	if isGzip(filepath.Join(dir, "missing")) {
		t.Fatal("不存在的文件不应被识别为 gzip")
	}
}

// TestDownloadUnpacksArchive 端到端：从「只有 .tar.gz」的发布源下载并解包落盘
func TestDownloadUnpacksArchive(t *testing.T) {
	payload := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0x42}, minBinarySize)...)
	pkg := makeTarGz(t, "GoPanel-linux-amd64", payload)
	sum := sha256.Sum256(pkg)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
			_, _ = w.Write([]byte(hex.EncodeToString(sum[:]) + "  GoPanel-linux-amd64.tar.gz\n"))
		case strings.HasSuffix(r.URL.Path, ".tar.gz"):
			_, _ = w.Write(pkg)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, pendingFileName)
	cfg := LoadConfig()
	cfg.GOOS = `linux`
	cfg.GOARCH = `amd64`
	svc := &Service{cfg: cfg}

	url := srv.URL + "/download/v1.2.3/GoPanel-linux-amd64.tar.gz"
	result, err := svc.download(url, target)
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	if strings.Compare(result.Version, "1.2.3") != 0 {
		t.Fatalf("版本解析错误: %q", result.Version)
	}
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(content, payload) {
		t.Fatal("落盘内容应为解包后的裸二进制")
	}
	if result.Size != int64(len(payload)) {
		t.Fatalf("Size 应为裸二进制体积 %d，实际 %d", len(payload), result.Size)
	}
	if !isUpgradePackage(target) {
		t.Fatal("落盘的裸二进制应被识别为升级包")
	}
}
