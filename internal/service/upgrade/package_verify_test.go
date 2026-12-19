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
	"time"
)

// 升级包识别、SHA256SUMS 校验（HTTP / 文本）与升级包解包。

func TestIsUpgradePackage(t *testing.T) {
	// 校验对象是磁盘文件：须为 ≥1MB 的 ELF 可执行文件
	dir := t.TempDir()
	good := dir + "/gopanel"
	buf := make([]byte, minBinarySize)
	copy(buf, []byte{0x7f, 'E', 'L', 'F'})
	if err := os.WriteFile(good, buf, 0o755); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	if !isUpgradePackage(good) {
		t.Fatal("ELF 可执行文件应识别为升级包")
	}
	// 非 ELF 文件应拒绝并删除
	bad := dir + "/notes.txt"
	if err := os.WriteFile(bad, []byte("not an elf"), 0o755); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	if isUpgradePackage(bad) {
		t.Fatal("非 ELF 文件不应识别为升级包")
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatal("校验失败后应删除该文件")
	}
	if isUpgradePackage(dir) {
		t.Fatal("目录不应识别为升级包")
	}
	if isUpgradePackage(dir + "/missing") {
		t.Fatal("不存在文件不应识别为升级包")
	}
}

func TestVerifyAgainstChecksum(t *testing.T) {
	client := &http.Client{Timeout: 3 * time.Second}
	const asset = `GoPanel-linux-amd64.tar.gz`
	content := []byte("package-content")
	sum := sha256.Sum256(content)
	actual := hex.EncodeToString(sum[:])

	// 服务端提供汇总的 SHA256SUMS（含本附件条目）→ 通过
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, `/`+checksumFileName) {
			_, _ = w.Write([]byte(actual + "  " + asset + "\n" + strings.Repeat("f", 64) + "  GoPanel-linux-arm64.tar.gz\n"))
			return
		}
		_, _ = w.Write(content)
	}))
	defer srv.Close()
	verified, err := verifyAgainstChecksum(client, srv.URL+`/`+asset, asset, actual)
	if err != nil || !verified {
		t.Fatalf("匹配的校验和应实际比对通过: verified=%v err=%v", verified, err)
	}

	// 校验和不匹配 → 拒绝
	if _, err := verifyAgainstChecksum(client, srv.URL+`/`+asset, asset, strings.Repeat(`ab`, 32)); err == nil {
		t.Fatal("不匹配的校验和应拒绝")
	}

	// 汇总文件里没有本附件条目 → 拒绝（发布产物不完整，不能当作「无需校验」）
	if _, err := verifyAgainstChecksum(client, srv.URL+`/`+asset, `GoPanel-linux-armv6.tar.gz`, strings.Repeat(`ab`, 32)); err == nil {
		t.Fatal("汇总文件缺本附件条目应拒绝")
	}

	// 发布方未提供校验和（404）→ 拒绝（fail-closed，不能当作「无需校验」）
	noSum := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer noSum.Close()
	if verified, err := verifyAgainstChecksum(client, noSum.URL+`/`+asset, asset, actual); err == nil || verified {
		t.Fatalf("未提供校验和应拒绝: verified=%v err=%v", verified, err)
	}
}

// TestVerifyAgainstChecksumFetchFailure 汇总文件「提供了但取不到」必须报错：
// 这类失败若被当成「未提供」跳过，一重校验就在无人察觉时消失了。
func TestVerifyAgainstChecksumFetchFailure(t *testing.T) {
	client := &http.Client{Timeout: 3 * time.Second}
	const asset = `GoPanel-linux-amd64.tar.gz`

	// 服务端返回 500 → 取不到，必须报错
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer broken.Close()
	if _, err := verifyAgainstChecksum(client, broken.URL+`/`+asset, asset, strings.Repeat(`ab`, 32)); err == nil {
		t.Fatal("汇总文件 5xx 应报错而非跳过")
	}

	// 汇总文件为空 → 同样视为取不到
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("\n  \n"))
	}))
	defer empty.Close()
	if _, err := verifyAgainstChecksum(client, empty.URL+`/`+asset, asset, strings.Repeat(`ab`, 32)); err == nil {
		t.Fatal("空汇总文件应报错而非跳过")
	}
}

// TestVerifyChecksumText 覆盖上传路径：用户直接提供的 SHA256SUMS 正文。
func TestVerifyChecksumText(t *testing.T) {
	const asset = `GoPanel-linux-amd64.tar.gz`
	actual := strings.Repeat(`ab`, 32)
	if err := verifyChecksumText(actual+"  "+asset+"\n", asset, actual); err != nil {
		t.Fatalf("匹配的校验和应通过: %v", err)
	}
	if err := verifyChecksumText(actual+"  "+asset+"\n", asset, strings.Repeat(`cd`, 32)); err == nil {
		t.Fatal("不匹配的校验和应拒绝")
	}
	if err := verifyChecksumText("", asset, actual); err == nil {
		t.Fatal("空校验和文本应拒绝")
	}
	// 大小写不敏感（sha256sum 输出小写，用户粘贴可能大写）
	if err := verifyChecksumText(strings.ToUpper(actual)+"  "+asset+"\n", asset, actual); err != nil {
		t.Fatalf("大小写不同的摘要应视为匹配: %v", err)
	}
}

// TestChecksumOf 覆盖 SHA256SUMS 解析：默认两空格分隔、二进制模式的 * 前缀、
// 路径形式的文件名，以及无匹配条目。
func TestChecksumOf(t *testing.T) {
	sum := strings.Repeat(`ab`, 32)
	text := strings.Repeat("c", 64) + "  GoPanel-linux-amd64.tar.gz\n" +
		sum + " *dist/GoPanel-linux-arm64.tar.gz\n" +
		"not-a-checksum  GoPanel-linux-arm-softfloat.tar.gz\n"
	if got := checksumOf(text, `GoPanel-linux-arm64.tar.gz`); strings.Compare(got, sum) != 0 {
		t.Fatalf("二进制模式的 * 前缀应被剥离, got %q", got)
	}
	if got := checksumOf(text, `GoPanel-linux-arm-softfloat.tar.gz`); strings.Compare(got, ``) != 0 {
		t.Fatalf("非法摘要不应命中, got %q", got)
	}
	if got := checksumOf(text, `GoPanel-linux-mips.tar.gz`); strings.Compare(got, ``) != 0 {
		t.Fatalf("无匹配条目应返回空串, got %q", got)
	}
}

// TestExtractPackage 覆盖解包：正常单文件、包内多文件（取同名者）、
// 非 gzip、包内无 ELF。
func TestExtractPackage(t *testing.T) {
	dir := t.TempDir()
	elf := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte{0}, minBinarySize)...)

	// 正常：包内单个 ELF（同名）
	pkg := filepath.Join(dir, `GoPanel-linux-amd64.tar.gz`)
	writePackage(t, pkg, map[string][]byte{`GoPanel-linux-amd64`: elf})
	got, err := extractPackage(pkg, `GoPanel-linux-amd64.tar.gz`)
	if err != nil {
		t.Fatalf("正常压缩包应解包成功: %v", err)
	}
	if data, _ := os.ReadFile(got); len(data) != len(elf) {
		t.Fatalf("解出的二进制长度应为 %d", len(elf))
	}
	_ = os.Remove(got)

	// 多文件但无同名条目 → 失败（只认与附件同名的那一个）
	multi := filepath.Join(dir, `multi.tar.gz`)
	writePackage(t, multi, map[string][]byte{
		`README.md`:           []byte("docs"),
		`GoPanel-linux-arm64`: elf,
	})
	if _, err := extractPackage(multi, `GoPanel-linux-amd64.tar.gz`); err == nil {
		t.Fatal("包内无同名条目应解包失败")
	}

	// 非 gzip → 失败
	plain := filepath.Join(dir, `plain.tar.gz`)
	if err := os.WriteFile(plain, []byte("not gzip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractPackage(plain, `GoPanel-linux-amd64.tar.gz`); err == nil {
		t.Fatal("非 gzip 内容应解包失败")
	}

	// 包内非 ELF → 失败
	badPkg := filepath.Join(dir, `bad.tar.gz`)
	writePackage(t, badPkg, map[string][]byte{`GoPanel-linux-amd64`: []byte("not an elf")})
	if _, err := extractPackage(badPkg, `GoPanel-linux-amd64.tar.gz`); err == nil {
		t.Fatal("包内非 ELF 应解包失败")
	}
}

// writePackage 把 files 打成 dir/pkg（tar.gz，包内仅为文件名，不带目录前缀）
func writePackage(t *testing.T, pkg string, files map[string][]byte) {
	t.Helper()
	out, err := os.Create(pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for name, data := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}
