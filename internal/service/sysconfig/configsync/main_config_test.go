// main_config_test.go 主 Caddyfile 生成回归测试。
package configsync

import (
	"strings"
	"testing"
)

func TestMainCaddyfileContent(t *testing.T) {
	t.Setenv(envSiteAddress, `panel.example.com`)
	t.Setenv(envUpstream, `gopanel:12395`)
	t.Setenv(envHTTPPort, `81`)
	t.Setenv(envHTTPSPort, `2443`)

	got := mainCaddyfileContent()
	for _, want := range []string{
		`http_port 81`,
		`https_port 2443`,
		`import *.caddyfile`,
		`panel.example.com {`,
		`reverse_proxy gopanel:12395 {`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("生成内容缺少 %q\n---\n%s", want, got)
		}
	}
}

func TestMainCaddyfileContentDefaults(t *testing.T) {
	// 不设置任何环境变量：回落 localhost / gopanel:12395 / 80 / 443
	got := mainCaddyfileContent()
	for _, want := range []string{
		`http_port 80`,
		`https_port 443`,
		`localhost {`,
		`reverse_proxy gopanel:12395 {`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("生成内容缺少 %q\n---\n%s", want, got)
		}
	}
}
