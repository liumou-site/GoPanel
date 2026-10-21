package file

import "testing"

// TestSafeExtractPathRejectsBackslashEscape 反斜杠形式的归档条目同样视为分隔符，
// 不能让 `..\..\etc` 混过（在 Unix 上 `\` 是普通字符，Clean 不会处理）。
func TestSafeExtractPathRejectsBackslashEscape(t *testing.T) {
	root := t.TempDir()
	if _, err := safeExtractPath(root, `..\..\etc\passwd`); err == nil {
		t.Fatal(`反斜杠逃逸条目应被拒绝`)
	}
	if _, err := safeExtractPath(root, `a\b.txt`); err != nil {
		t.Fatalf(`归档内反斜杠分隔的正常条目应放行：%v`, err)
	}
}
