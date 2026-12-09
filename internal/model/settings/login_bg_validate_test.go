package settings

import (
	"strings"
	"testing"
)

func TestLoginBgImageContentType(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"cover.PNG", "image/png"},
		{" a.JPG ", "image/jpeg"},
		{"photo.jpeg", "image/jpeg"},
		{"x.webp", "image/webp"},
		{"x.gif", "image/gif"},
		{"x.avif", "image/avif"},
		{"x.bmp", "image/bmp"},
		{"x.svg", "image/svg+xml"},
		{"x.txt", ""},
		{"noext", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := LoginBgImageContentType(tc.name); strings.Compare(got, tc.want) != 0 {
			t.Errorf("LoginBgImageContentType(%q) = %q，期望 %q", tc.name, got, tc.want)
		}
	}
}

func TestNormalizeLoginBgSource(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"upload", LoginBgSourceUpload},
		{"  UPLOAD ", LoginBgSourceUpload},
		{"", LoginBgSourceURL},
		{"url", LoginBgSourceURL},
		{"javascript:alert(1)", LoginBgSourceURL},
	}
	for _, tc := range cases {
		if got := NormalizeLoginBgSource(tc.in); strings.Compare(got, tc.want) != 0 {
			t.Errorf("NormalizeLoginBgSource(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeLoginBgMask(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{-1, 0}, {-100, 0}, {0, 0}, {40, 40}, {100, 100}, {101, 100}, {999, 100},
	}
	for _, tc := range cases {
		if got := NormalizeLoginBgMask(tc.in); got != tc.want {
			t.Errorf("NormalizeLoginBgMask(%d) = %d，期望 %d", tc.in, got, tc.want)
		}
	}
}

func TestValidateLoginBgURL(t *testing.T) {
	valid := []string{
		" /assets/bg.png ",
		"/api/auth/login-bg/image?v=1",
		"https://example.com/bg.png",
		"http://example.com/a.jpg",
	}
	for _, in := range valid {
		got, err := ValidateLoginBgURL(in)
		if err != nil {
			t.Errorf("ValidateLoginBgURL(%q) 应通过，实际报错: %v", in, err)
			continue
		}
		if strings.Compare(got, strings.TrimSpace(in)) != 0 {
			t.Errorf("ValidateLoginBgURL(%q) = %q，期望去空白后原值", in, got)
		}
	}

	invalid := []string{
		"", "   ",
		"//evil.com/x.png",
		"javascript:alert(1)",
		"data:image/png;base64,AAAA",
		"bg.png",
		"https://",
		"ftp://example.com/a.png",
		strings.Repeat("a", loginBgMaxURLLen+1),
	}
	for _, in := range invalid {
		if got, err := ValidateLoginBgURL(in); err == nil {
			t.Errorf("ValidateLoginBgURL(%q) 应被拒绝，实际通过并返回 %q", in, got)
		}
	}
}

func TestLoginBgImageURL(t *testing.T) {
	if got := LoginBgImageURL(1700000000); strings.Compare(got, "/api/auth/login-bg/image?v=1700000000") != 0 {
		t.Fatalf("LoginBgImageURL = %q，期望带缓存戳的匿名地址", got)
	}
}
