package container

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeComposeCustomDirRejectsTraversal(t *testing.T) {
	root := filepath.Join(composeCustomRoot(), `inside`)
	if got, ok := safeComposeCustomDir(`inside`); !ok || strings.Compare(got, root) != 0 {
		t.Fatalf("合法项目名应返回目录，got=%q ok=%v", got, ok)
	}
	for _, name := range []string{``, `..`, `../outside`, `a/b`, `/etc`, `UP`, `a b`} {
		if got, ok := safeComposeCustomDir(name); ok {
			t.Fatalf("项目名 %q 不应通过校验，got=%q", name, got)
		}
	}
}
