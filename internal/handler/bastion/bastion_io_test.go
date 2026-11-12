package bastion

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestZipName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "bastion-hosts.zip"},
		{"hosts", "hosts.zip"},
		{"hosts.csv", "hosts.zip"},
		{"a.b.csv", "a.b.zip"},
		{".hidden", ".hidden.zip"}, // 点在最前（idx=0）不截断
	}
	for _, tc := range cases {
		if got := zipName(tc.in); got != tc.want {
			t.Errorf("zipName(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestImportExtensionAndAllowlist(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"hosts.csv", ".csv"},
		{"a.b.txt", ".txt"},
		{"noext", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := importExtension(tc.name); got != tc.want {
			t.Errorf("importExtension(%q) = %q，期望 %q", tc.name, got, tc.want)
		}
	}
	for _, ext := range bastionImportExtensions {
		if !isImportExtension(ext) {
			t.Errorf("isImportExtension(%q) 应为 true（来自允许清单）", ext)
		}
	}
	for _, ext := range []string{"", ".exe", ".CSV", ".php"} {
		if isImportExtension(ext) {
			t.Errorf("isImportExtension(%q) 应为 false（严格小写匹配）", ext)
		}
	}
}

func TestFormBool(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query string
		want  bool
	}{
		{"", false},
		{"?overwrite=Y", true},
		{"?overwrite=y", true},
		{"?overwrite=TRUE", true},
		{"?overwrite=true", true},
		{"?overwrite=N", false},
		{"?overwrite=1", false},
		{"?overwrite=random", false},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/x"+tc.query, nil)
		if got := formBool(c, "overwrite"); got != tc.want {
			t.Errorf("formBool(%q) = %v，期望 %v", tc.query, got, tc.want)
		}
	}
}

func TestFormValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/x?note=%20%20hello%20%20", nil)
	if got := formValue(c, "note"); got != "hello" {
		t.Errorf("formValue 应回退查询参数并去空白，实际 %q", got)
	}
	if got := formValue(c, "missing"); got != "" {
		t.Errorf("缺失参数应返回空串，实际 %q", got)
	}
}
