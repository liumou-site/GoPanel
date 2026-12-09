package file

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	filedata "cnb.cool/liumou178/GoPanel/internal/model/file"
)

// withRoot 把文件管理根目录指向临时目录（测试结束后恢复）。
func withRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(EnvRoot, root)
	ResetRoot()
	t.Cleanup(ResetRoot)
	return root
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCompressExtractRoundTrip(t *testing.T) {
	root := withRoot(t)
	writeTestFile(t, filepath.Join(root, "site", "index.html"), "<html></html>")
	writeTestFile(t, filepath.Join(root, "site", "sub", "a.txt"), "aaa")

	for _, format := range []string{filedata.ArchiveZip, filedata.ArchiveTar, filedata.ArchiveGz} {
		name := "site-" + strings.ReplaceAll(format, ".", "_")
		if _, err := Svc.Compress(filedata.CompressParams{
			Paths: []string{`site`}, Target: ``, Name: name, Format: format,
		}); err != nil {
			t.Fatalf("压缩 %s 失败: %v", format, err)
		}
		target := "out-" + strings.ReplaceAll(format, ".", "_")
		if _, err := Svc.Extract(name+suffixOf(format), target); err != nil {
			t.Fatalf("解压 %s 失败: %v", format, err)
		}
		content, err := os.ReadFile(filepath.Join(root, target, "site", "sub", "a.txt"))
		if err != nil {
			t.Fatalf("解压后文件缺失 %s: %v", format, err)
		}
		if strings.Compare(string(content), "aaa") != 0 {
			t.Fatalf("解压内容不符 %s: %q", format, content)
		}
	}

	if _, err := Svc.Compress(filedata.CompressParams{Paths: []string{`site`}, Name: `x`, Format: `rar`}); err == nil {
		t.Fatal("不支持的格式应报错")
	}
	if _, err := Svc.Compress(filedata.CompressParams{Paths: []string{}, Name: `x`, Format: filedata.ArchiveZip}); err == nil {
		t.Fatal("空路径列表应报错")
	}
}

func suffixOf(format string) string {
	return map[string]string{
		filedata.ArchiveZip: `.zip`,
		filedata.ArchiveTar: `.tar`,
		filedata.ArchiveGz:  `.tar.gz`,
	}[format]
}

func TestExtractRejectsZipSlip(t *testing.T) {
	root := withRoot(t)
	// 构造含 ../ 逃逸条目的 zip
	archive := filepath.Join(root, "evil.zip")
	if err := os.WriteFile(archive, zipWithEntry(t, "../escape.txt", "pwned"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Svc.Extract(`evil.zip`, `out`); err == nil {
		t.Fatal("zip-slip 条目应被拒绝")
	}
	if _, err := os.Stat(filepath.Join(root, "escape.txt")); !os.IsNotExist(err) {
		t.Fatal("逃逸文件不应落盘")
	}
}

func TestUsageAndLocate(t *testing.T) {
	root := withRoot(t)
	writeTestFile(t, filepath.Join(root, "data", "a.bin"), strings.Repeat("x", 100))
	writeTestFile(t, filepath.Join(root, "data", "b.bin"), strings.Repeat("y", 50))

	usage, err := Svc.Usage(`data`)
	if err != nil {
		t.Fatal(err)
	}
	if usage.Bytes != 150 || usage.FileCount != 2 {
		t.Fatalf("统计不符: %+v", usage)
	}

	rel, err := Svc.Locate(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(rel, "data") != 0 {
		t.Fatalf("定位不符: %q", rel)
	}
	if _, err := Svc.Locate(filepath.Dir(root)); err == nil {
		t.Fatal("根目录之外的路径应报错")
	}
}

func TestLocateWithSystemRoot(t *testing.T) {
	// 根目录为整个文件系统根（二进制宿主机安装的默认值）：
	// 任意绝对路径都应在文件管理范围内，根目录本身定位为空串。
	sysRoot, err := filepath.Abs(string(filepath.Separator)) // 如 C:\ 或 /
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvRoot, sysRoot)
	ResetRoot()
	t.Cleanup(ResetRoot)

	abs := filepath.Join(sysRoot, "etc") // 如 C:\etc 或 /etc
	rel, err := Svc.Locate(abs)
	if err != nil {
		t.Fatalf("系统根下路径 %q 应可定位，实际报错 %v", abs, err)
	}
	if strings.Compare(rel, ``) == 0 {
		t.Fatalf("Locate(%q) 应返回非空相对路径", abs)
	}
	if rel, err := Svc.Locate(sysRoot); err != nil || strings.Compare(rel, ``) != 0 {
		t.Fatalf("Locate(根目录) = %q, %v; 期望空串", rel, err)
	}
}

func TestUploadAndLimits(t *testing.T) {
	root := withRoot(t)
	if _, err := Svc.Mkdir(`up`); err != nil {
		t.Fatal(err)
	}
	rel, err := Svc.Upload(UploadParams{Dir: `up`, Name: `a.txt`, Reader: strings.NewReader("hello"), Size: 5})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(rel, "up/a.txt") != 0 {
		t.Fatalf("上传路径不符: %q", rel)
	}
	if _, err := Svc.Upload(UploadParams{Dir: `up`, Name: `a.txt`, Reader: strings.NewReader("x")}); err == nil {
		t.Fatal("未勾选覆盖时应拒绝重名")
	}
	if _, err := Svc.Upload(UploadParams{Dir: `up`, Name: `a.txt`, Reader: strings.NewReader("x"), Size: 9}); err == nil {
		t.Fatal("字节数不符应报错")
	}
	if _, err := Svc.Upload(UploadParams{Dir: `up`, Name: `../x`, Reader: strings.NewReader("x")}); err == nil {
		t.Fatal("越界文件名应报错")
	}
	if _, err := os.Stat(filepath.Join(root, "up", "a.txt")); err != nil {
		t.Fatal("上传文件不存在")
	}
}

// zipWithEntry 构造包含指定条目名的 zip 归档字节（测试 zip-slip 防护）。
func zipWithEntry(t *testing.T, name, content string) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestUploadChunkedAppend 分片上传语义：首片独占/覆盖写，后续分片 O_APPEND 追加；
// 与前端 64MB 切片 + append=true 的调用序列对齐。
func TestUploadChunkedAppend(t *testing.T) {
	withRoot(t)
	root := withRootDir(t)

	// 上传要求目标目录已存在
	if err := os.MkdirAll(filepath.Join(root, `chunk`), 0o755); err != nil {
		t.Fatal(err)
	}

	// 首片（append=false）+ 第二片（append=true）→ 内容拼接
	if _, err := Svc.Upload(UploadParams{Dir: `chunk`, Name: `big.bin`, Reader: strings.NewReader("AAAA"), Size: 4}); err != nil {
		t.Fatalf("首片写入失败: %v", err)
	}
	if _, err := Svc.Upload(UploadParams{Dir: `chunk`, Name: `big.bin`, Reader: strings.NewReader("BBBBBB"), Size: 6, Append: true}); err != nil {
		t.Fatalf("分片追加失败: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, `chunk`, `big.bin`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Compare(string(data), "AAAABBBBBB") != 0 {
		t.Fatalf("分片拼接结果异常: %q", string(data))
	}

	// 首片未勾选覆盖且文件已存在 → 报错（触发前端整体重传的覆盖确认）
	if _, err := Svc.Upload(UploadParams{Dir: `chunk`, Name: `big.bin`, Reader: strings.NewReader("X"), Size: 1}); err == nil {
		t.Fatal("已存在且未勾选覆盖应报错")
	}
	// 勾选覆盖 → 截断重写（整体重传语义）
	if _, err := Svc.Upload(UploadParams{Dir: `chunk`, Name: `big.bin`, Reader: strings.NewReader("RETRY"), Size: 5, Overwrite: true}); err != nil {
		t.Fatalf("覆盖重传失败: %v", err)
	}
	data, _ = os.ReadFile(filepath.Join(root, `chunk`, `big.bin`))
	if strings.Compare(string(data), "RETRY") != 0 {
		t.Fatalf("覆盖重写结果异常: %q", string(data))
	}
}

// withRootDir 返回当前测试根目录（便于断言落盘内容）
func withRootDir(t *testing.T) string {
	t.Helper()
	root := os.Getenv(EnvRoot)
	if strings.Compare(root, ``) == 0 {
		t.Fatal("测试根目录未设置")
	}
	return root
}
