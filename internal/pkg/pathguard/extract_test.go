// extract_test.go 归档条目路径校验：穿越、绝对路径、链接逃逸。
package pathguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEntryPathReject 条目名越界一律拒绝。
func TestEntryPathReject(t *testing.T) {
	root := t.TempDir()
	for _, entry := range []string{
		`../evil.txt`, `/etc/passwd`, `..\\..\\evil.txt`, `a/../../evil.txt`,
		`C:/win.txt`, ``, `  `,
	} {
		if _, err := EntryPath(root, entry); err == nil {
			t.Errorf("EntryPath(%q) 应当失败", entry)
		}
	}
}

// TestEntryPathAccept 正常条目解析到 root 之下。
func TestEntryPathAccept(t *testing.T) {
	root := t.TempDir()
	cases := map[string]string{
		`a.txt`:       `a.txt`,
		`sub/b.txt`:   `sub/b.txt`,
		`./sub/b.txt`: `sub/b.txt`,
		`sub/../b`:    `b`,
	}
	for entry, want := range cases {
		got, err := EntryPath(root, entry)
		if err != nil {
			t.Fatalf("EntryPath(%q) 失败: %v", entry, err)
		}
		if strings.Compare(got, filepath.Join(root, filepath.FromSlash(want))) != 0 {
			t.Errorf("EntryPath(%q) = %q, 期望 %q", entry, got, filepath.Join(root, want))
		}
	}
}

// TestLinkWithin 符号链接目标必须相对且不逃逸。
func TestLinkWithin(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, `sub`, `link`)
	ok := []string{`file.txt`, `../sibling`, `sub2/x`}
	for _, name := range ok {
		if err := LinkWithin(root, target, name); err != nil {
			t.Errorf("LinkWithin(%q) 应当通过: %v", name, err)
		}
	}
	bad := []string{`/etc`, `../../etc`, ``, `..\\..\\etc`}
	for _, name := range bad {
		if err := LinkWithin(root, target, name); err == nil {
			t.Errorf("LinkWithin(%q) 应当失败", name)
		}
	}
}

// TestNoSymlinkEscape 先建外链再往里写：真实路径复核必须拦住。
func TestNoSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, `link`)
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := NoSymlinkEscape(root, filepath.Join(link, `evil.txt`)); err == nil {
		t.Error(`指向外部的链接应被拒绝`)
	}
	inside := filepath.Join(root, `dir`)
	if err := os.MkdirAll(inside, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := NoSymlinkEscape(root, filepath.Join(inside, `ok.txt`)); err != nil {
		t.Errorf("根目录内路径应通过: %v", err)
	}
}
