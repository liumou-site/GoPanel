package app

import (
	"strings"
	"testing"

	"cnb.cool/liumou.site/GoPanel/internal/config"
)

// ---------- 站点地址前缀 ----------

func TestResolveBaseURL(t *testing.T) {
	// 显式传入优先，且缺协议时补 http://
	t.Setenv(envHostBare, "")
	t.Setenv(envPortBare, "")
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

func TestFirstBareBaseEnv(t *testing.T) {
	cases := []struct {
		name string
		host string
		port string
		want string
	}{
		{"都未设置", "", "", ""},
		{"只有 host", "panel.example.com", "", "panel.example.com"},
		{"只有 port", "", "8080", ":8080"},
		{"host + port", "panel.example.com", "8080", "panel.example.com:8080"},
		{"host 自带协议", "https://panel.example.com", "8080", "https://panel.example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(envHostBare, c.host)
			t.Setenv(envPortBare, c.port)
			got := firstBareBaseEnv()
			if c.name == "只有 port" {
				// 主机名由运行环境决定，只校验端口后缀
				if !strings.HasSuffix(got, ":8080") {
					t.Fatalf("应带端口 8080: %q", got)
				}
				return
			}
			if got != c.want {
				t.Fatalf("firstBareBaseEnv() = %q, want %q", got, c.want)
			}
		})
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
