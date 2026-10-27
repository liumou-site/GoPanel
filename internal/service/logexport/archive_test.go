// archive_test.go 导出包：脱敏、尾部截断、份数与总量上限、目录扫描。
package logexport

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useLogDir 把日志目录切到临时目录（logger 目录按进程缓存，须 Init 触发失效）。
func useLogDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv(loggerEnvLogDir, dir)
	loggerReload()
	t.Cleanup(loggerReload)
}

// readZip 解析 ZIP 内容为「条目名 → 文本」。
func readZip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("解析 ZIP 失败: %v", err)
	}
	out := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("打开条目 %s 失败: %v", f.Name, err)
		}
		content, _ := io.ReadAll(rc)
		_ = rc.Close()
		out[f.Name] = string(content)
	}
	return out
}

func TestRedactLine(t *testing.T) {
	cases := map[string]string{
		`{"authorization":"Bearer abc.def-123"}`: `{"authorization":"Bearer ***"}`,
		`{"x-api-key":"sk-live-1234"}`:           `{"x-api-key":"***"}`,
		`{"password":"hunter2"}`:                 `{"password":"***"}`,
		`{"private_key":"-----BEGIN"}`:           `{"private_key":"***"}`,
		`{"cookie":"gopanel-admin-token=abc"}`:   `{"cookie":"***"}`,
		`{"message":"普通日志不该被动"}`:                 `{"message":"普通日志不该被动"}`,
		`{"access_key":"AKID"}`:                  `{"access_key":"***"}`,
	}
	for in, want := range cases {
		if got := redactLine(in); got != want {
			t.Errorf("redactLine(%q)\n = %q\n want %q", in, got, want)
		}
	}
}

func TestWriteZipIncludesReadmeAndRedacts(t *testing.T) {
	dir := t.TempDir()
	useLogDir(t, dir)
	if err := os.WriteFile(filepath.Join(dir, mainLogName),
		[]byte(`{"level":"info","message":"ok"}`+"\n"+`{"level":"error","authorization":"Bearer secret-token"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	st := StatusNow()
	var buf bytes.Buffer
	names, _, err := WriteZip(&buf, st)
	if err != nil {
		t.Fatalf("WriteZip 失败: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("应写入 README + 主日志，实际 %v", names)
	}
	entries := readZip(t, buf.Bytes())
	log, ok := entries[mainLogName]
	if !ok {
		t.Fatalf("包内缺少主日志: %v", names)
	}
	if strings.Contains(log, "secret-token") {
		t.Error("凭据未脱敏")
	}
	if !strings.Contains(log, `"message":"ok"`) {
		t.Error("普通日志内容被误改")
	}
	if !strings.Contains(entries[readmeName], mainLogName) {
		t.Error("README 未列出收录文件")
	}
	if st.MaxMB <= 0 || st.Dir != dir {
		t.Errorf("状态字段异常: %+v", st)
	}
}

func TestScanPrefersMainLogAndCapsFiles(t *testing.T) {
	dir := t.TempDir()
	useLogDir(t, dir)
	if err := os.WriteFile(filepath.Join(dir, mainLogName), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 造 12 份轮转历史：应只收录 10 份且主日志排第一，其余被列入 Excluded
	for i := range 12 {
		name := filepath.Join(dir, `gopanel.log.20250101-1200`+string(rune('0'+i))+`.log`)
		if err := os.WriteFile(name, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := StatusNow()
	if len(st.Files) != maxFiles {
		t.Fatalf("应收录 %d 份，实际 %d", maxFiles, len(st.Files))
	}
	if st.Files[0].Name != mainLogName {
		t.Errorf("主日志应排第一，实际 %s", st.Files[0].Name)
	}
	if len(st.Excluded) == 0 {
		t.Error("超量未在 Excluded 中说明")
	}
}

func TestWriteZipTruncatesLargeFile(t *testing.T) {
	dir := t.TempDir()
	useLogDir(t, dir)
	// 构造一个超过单文件上限的日志：前半是半行垃圾，尾部才是真日志
	filler := strings.Repeat(`{"level":"info","message":"filler"}`+"\n", int(maxFileBytes/(32))+1)
	f, err := os.Create(filepath.Join(dir, mainLogName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString(filler + `{"level":"error","message":"tail-hit"}` + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	st := StatusNow()
	if st.Files[0].Size <= maxFileBytes {
		t.Skip("构造的文件未超过上限")
	}
	var buf bytes.Buffer
	if _, _, err := WriteZip(&buf, st); err != nil {
		t.Fatalf("WriteZip 失败: %v", err)
	}
	entries := readZip(t, buf.Bytes())
	content, ok := entries[mainLogName+tailMarker]
	if !ok {
		t.Fatalf("应写出尾部条目，实际 %v", entries)
	}
	if !strings.Contains(content, "tail-hit") {
		t.Error("尾部内容缺失")
	}
	if len(content) > int(maxFileBytes) {
		t.Errorf("尾部内容超限: %d", len(content))
	}
}

// TestStatusEmptyDirJSON 空日志目录时 files/excluded 必须是 []，不能是 null
// （前端直接读 status.files.length，null 会让整个设置页崩掉）。
func TestStatusEmptyDirJSON(t *testing.T) {
	useLogDir(t, t.TempDir())
	st := StatusNow()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("序列化状态失败: %v", err)
	}
	for _, key := range []string{`"files":[]`, `"excluded":[]`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("空目录下应输出 %s，实际 %s", key, raw)
		}
	}
}

// TestStatusUnreadableDirJSON 日志目录不存在时同样不能输出 null。
func TestStatusUnreadableDirJSON(t *testing.T) {
	useLogDir(t, filepath.Join(t.TempDir(), "missing"))
	st := StatusNow()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("序列化状态失败: %v", err)
	}
	if strings.Contains(string(raw), `null`) {
		t.Errorf("状态里不应出现 null: %s", raw)
	}
	if !strings.Contains(string(raw), `"files":[]`) {
		t.Errorf("目录不可读时 files 应为 []: %s", raw)
	}
	if len(st.Excluded) == 0 {
		t.Error("目录不可读应写入 excluded")
	}
}
