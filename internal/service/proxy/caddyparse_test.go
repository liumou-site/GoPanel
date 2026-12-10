// caddyparse_test.go caddy 站点块解析的纯函数单测。
package proxy

import (
	"strings"
	"testing"
)

// 端口型站点地址没有主机名：文件名 / 站点名不能退化成裸端口号。
func TestSanitizeCaddyNamePortOnly(t *testing.T) {
	cases := map[string]string{
		`:80`:        `default-80`,
		`:8443`:      `default-8443`,
		`:80/path`:   `default-80`,
		`a.com`:      `a.com`,
		`a.com:8080`: `a.com-8080`,
	}
	for key, want := range cases {
		if got := sanitizeCaddyName(key); strings.Compare(got, want) != 0 {
			t.Errorf(`sanitizeCaddyName(%q) = %q, want %q`, key, got, want)
		}
	}
}
