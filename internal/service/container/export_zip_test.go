package container

import (
	"archive/zip"
	"bytes"
	"io"
	"sort"
	"strings"
	"testing"
	"time"
)

// testZip 测试用 zip 写入器（持有缓冲区，便于关闭后读回）。
type testZip struct {
	zw  *zip.Writer   // zip 写入器
	buf *bytes.Buffer // 底层缓冲区
}

// newTestZip 创建测试用 zip。
func newTestZip() *testZip {
	buf := &bytes.Buffer{}
	return &testZip{zw: zip.NewWriter(buf), buf: buf}
}

// finish 关闭写入器并读回全部条目（名称 → 内容）。
func (z *testZip) finish(t *testing.T) map[string]string {
	t.Helper()
	if err := z.zw.Close(); err != nil {
		t.Fatalf(`关闭 zip 失败: %v`, err)
	}
	return readZip(t, z.buf.Bytes())
}

// keysOf 返回键的排序副本（便于断言）。
func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// readZip 读取 zip 内的全部条目（名称 → 内容）。
func readZip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf(`压缩包不可读: %v`, err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf(`打开条目 %s 失败: %v`, f.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf(`读取条目 %s 失败: %v`, f.Name, err)
		}
		out[f.Name] = string(data)
	}
	return out
}

func TestWriteZipFileAndReadBack(t *testing.T) {
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	if err := writeZipFile(zw, "a-compose.yml", []byte("services: {}\n")); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	if err := writeZipFile(zw, "README.md", []byte("# hi\n")); err != nil {
		t.Fatalf(`写入失败: %v`, err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf(`关闭失败: %v`, err)
	}
	files := readZip(t, buf.Bytes())
	if strings.Compare(files["a-compose.yml"], "services: {}\n") != 0 || strings.Compare(files["README.md"], "# hi\n") != 0 {
		t.Fatalf(`压缩包内容不符: %v`, files)
	}
}

func TestUniqueName(t *testing.T) {
	seen := map[string]int{}
	names := []string{}
	for _, n := range []string{"web-compose", "api-compose", "web-compose", "web-compose"} {
		names = append(names, uniqueName(seen, n))
	}
	want := []string{"web-compose", "api-compose", "web-compose-2", "web-compose-3"}
	for i := range want {
		if strings.Compare(names[i], want[i]) != 0 {
			t.Fatalf(`重名处理错误: %v 期望 %v`, names, want)
		}
	}
}

func TestManifestContainsSummary(t *testing.T) {
	result := &FullExportResult{
		GeneratedAt: time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC),
		Count:       5,
		Files:       []string{"b-compose.yml", "a-compose.yml", "compose/shop/docker-compose.yml"},
		Projects:    []ComposeProjectStat{{Project: "shop", Count: 3, Files: []string{"compose/shop/docker-compose.yml"}}},
		Skipped:     []string{"web（读取配置失败: context deadline exceeded）"},
		Warnings:    []string{"[web] 绑定挂载 /srv 保留宿主机绝对路径"},
	}
	text := manifest(result)
	for _, want := range []string{
		"# GoPanel 容器配置导出",
		"2026-09-17 12:00:00",
		"共 5 个容器",
		"a-compose.yml",
		"## 编排项目（原始 yml，未改写）",
		"`shop`（3 个容器）",
		"web（读取配置失败: context deadline exceeded）",
		"绑定挂载 /srv",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf(`README 缺少 %q:\n%s`, want, text)
		}
	}
}

func TestParseLoadedImages(t *testing.T) {
	output := strings.Join([]string{
		"Loaded image: nginx:latest",
		"Loaded image: gopanel/backend:v1.2.3, gopanel/backend:latest",
		"already exists",
		"",
	}, "\n")
	got := parseLoadedImages(output)
	want := []string{"nginx:latest", "gopanel/backend:v1.2.3", "gopanel/backend:latest"}
	if len(got) != len(want) {
		t.Fatalf(`解析结果数量错误: %v`, got)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Fatalf(`解析结果错误: %v 期望 %v`, got, want)
		}
	}
}

func TestSupportedArchive(t *testing.T) {
	ok := []string{"a.tar", "a.TAR.GZ", "a.tgz", "a.tar.zst"}
	bad := []string{"a.zip", "a", "a.tar.7z"}
	for _, n := range ok {
		if !supportedArchive(n) {
			t.Fatalf(`%s 应被接受`, n)
		}
	}
	for _, n := range bad {
		if supportedArchive(n) {
			t.Fatalf(`%s 应被拒绝`, n)
		}
	}
}

func TestComposeExportResultNaming(t *testing.T) {
	c := sampleInspect(t)
	res, err := composeExportResult(c)
	if err != nil {
		t.Fatalf(`生成失败: %v`, err)
	}
	if strings.Compare(res.FileName, "web-demo-compose.yml") != 0 {
		t.Fatalf(`文件名错误: %s`, res.FileName)
	}
	if !strings.HasPrefix(string(res.Content), "# 由 GoPanel 容器管理导出") {
		t.Fatalf(`缺少文件头注释:\n%s`, res.Content)
	}
}
