package app

import (
	"strings"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/config"
)

// ---------- 站点地址前缀 ----------

func TestResolveBaseURL(t *testing.T) {
	// 显式传入优先，且缺协议时补 http://
	t.Setenv(envBaseURL, "")
	if got := resolveBaseURL(&config.Config{}, "https://panel.example.com"); got != "https://panel.example.com" {
		t.Fatalf("显式站点地址被改写: %q", got)
	}
	if got := resolveBaseURL(&config.Config{}, "panel.example.com:8443"); got != "http://panel.example.com:8443" {
		t.Fatalf("缺协议应补 http://: %q", got)
	}
	if got := resolveBaseURL(&config.Config{}, "https://panel.example.com/"); got != "https://panel.example.com" {
		t.Fatalf("末尾斜杠应剔除: %q", got)
	}
	// 未传时按主机名 + 监听端口推断
	cfg := &config.Config{Server: config.Server{Port: 18080}}
	got := resolveBaseURL(cfg, "")
	if !strings.HasPrefix(got, "http://") || !strings.HasSuffix(got, ":18080") {
		t.Fatalf("应按主机名与端口推断: %q", got)
	}
	// 端口为 0（未加载配置）时回退默认端口
	if got := resolveBaseURL(&config.Config{}, ""); !strings.HasSuffix(got, ":12395") {
		t.Fatalf("端口缺省应回退 %d: %q", config.DefaultPort, got)
	}
}

func TestWithScheme(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.com": "https://a.com",
		"http://a.com":  "http://a.com",
		"a.com":         "http://a.com",
		"a.com:8080/":   "http://a.com:8080",
		"  a.com  ":     "http://a.com",
	} {
		if got := withScheme(in); got != want {
			t.Errorf("withScheme(%q) = %q, want %q", in, got, want)
		}
	}
}
