package safeentry

import (
	"testing"
)

// 安全入口：路径生成/规范化/保留路径/安装检查（纯内存，无系统依赖）。

func TestGenerateSafeEntryPath(t *testing.T) {
	p := GenerateSafeEntryPath()
	if len(p) < 6 || len(p) > 32 {
		t.Fatalf("生成路径长度应在 6-32 位: %q", p)
	}
	for reserved := range safeEntryReservedPaths() {
		if p == reserved {
			t.Fatalf("生成路径不应与保留路径冲突: %q", p)
		}
	}
}

func TestNormalizeSafeEntryPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"/guard42", "guard42", false},
		{"guard42", "guard42", false},
		{"/login", "", true},
		{"/setup", "", true},
		{"/logout", "", true},
		{"", "", true},
		{"/guard", "", true},      // 过短（<6 位）
		{"/with space", "", true}, // 非法字符
		{"/UPPER", "", true},      // 非法字符
	}
	for _, c := range cases {
		got, err := NormalizeSafeEntryPath(c.in)
		if (err != nil) != c.err {
			t.Errorf("NormalizeSafeEntryPath(%q) err=%v, 期望 err=%v", c.in, err, c.err)
			continue
		}
		if !c.err && got != c.want {
			t.Errorf("NormalizeSafeEntryPath(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

func TestPendingInstallPath(t *testing.T) {
	for _, p := range []string{"/", "/index.html", "/index", "/setup"} {
		if !isPendingInstallPath(p) {
			t.Errorf("%q 应判定为待安装路径", p)
		}
	}
	for _, p := range []string{"/login", "/guard42", "/api/upstream", "/install"} {
		if isPendingInstallPath(p) {
			t.Errorf("%q 不应判定为待安装路径", p)
		}
	}
}

func TestInstallChecker(t *testing.T) {
	installed := false
	SetSafeEntryInstallChecker(func() bool { return installed })
	if Installed() {
		t.Fatal("安装检查器返回 false 时应判定未安装")
	}
	installed = true
	if !Installed() {
		t.Fatal("安装检查器返回 true 时应判定已安装")
	}
}

func TestReservedPaths(t *testing.T) {
	reserved := safeEntryReservedPaths()
	for _, p := range []string{"login", "setup", "logout", "api"} {
		if _, ok := reserved[p]; !ok {
			t.Errorf("保留路径缺少 %q", p)
		}
	}
}
