package app

import (
	"os"
	"slices"
	"strings"
	"testing"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/config"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/netaddr"
)

// ---------- 站点地址前缀 ----------

const loopbackBase = "http://127.0.0.1:18080"

// 显式站点地址（-se=URL / GOPANEL_BASE_URL）：只给这一条，网卡 IP 一律不参与
func TestResolveBaseURLsExplicit(t *testing.T) {
	t.Setenv(envBaseURL, "")
	got := resolveBaseURLs(&config.Config{}, "https://panel.example.com")
	if len(got) != 1 || got[0] != "https://panel.example.com" {
		t.Fatalf("显式站点地址应单条返回: %v", got)
	}
	got = resolveBaseURLs(&config.Config{}, "panel.example.com:8443")
	if len(got) != 1 || got[0] != "http://panel.example.com:8443" {
		t.Fatalf("缺协议应补 http://: %v", got)
	}
	got = resolveBaseURLs(&config.Config{}, "https://panel.example.com/")
	if len(got) != 1 || got[0] != "https://panel.example.com" {
		t.Fatalf("末尾斜杠应剔除: %v", got)
	}
}

// 未传站点地址时列出本机所有可用入口：网卡 IP 拼的完整 URL 在前，回环在列，
// 主机名推断的地址兜底垫后——主机名不解析的机器也能拿到可点开的地址
func TestResolveBaseURLsFromInterfaces(t *testing.T) {
	t.Setenv(envBaseURL, "")
	cfg := &config.Config{Server: config.Server{Port: 18080}}
	got := resolveBaseURLs(cfg, "")
	if len(got) < 2 {
		t.Fatalf("至少应给出回环与主机名两条入口: %v", got)
	}
	if got[len(got)-1] != loopbackBase {
		// 回环由 netaddr.Hosts() 排在网卡之后，主机名推断的地址再垫最后一层
		hostname, _ := os.Hostname()
		if want := netaddr.HostBaseURL(hostname, 18080); got[len(got)-1] != want {
			t.Fatalf("末条应为主机名入口 %q: %v", want, got)
		}
	}
	for _, u := range got {
		if !strings.HasPrefix(u, "http://") || !strings.HasSuffix(u, ":18080") {
			t.Fatalf("前缀格式不符: %q（全部: %v）", u, got)
		}
	}
	if !slices.Contains(got, loopbackBase) {
		t.Fatalf("应包含回环入口: %v", got)
	}
}

// 主机名推断的地址已在列表里时不重复追加（回环境主机名恰为某个 IP 的少见情况）
func TestResolveBaseURLsDedup(t *testing.T) {
	t.Setenv(envBaseURL, "")
	got := resolveBaseURLs(&config.Config{}, "")
	seen := map[string]bool{}
	for _, u := range got {
		if seen[u] {
			t.Fatalf("入口地址重复: %q（全部: %v）", u, got)
		}
		seen[u] = true
	}
}

// 端口为 0（未加载配置）时回退默认端口
func TestResolveBaseURLsDefaultPort(t *testing.T) {
	t.Setenv(envBaseURL, "")
	for _, u := range resolveBaseURLs(&config.Config{}, "") {
		if !strings.HasSuffix(u, ":12395") {
			t.Fatalf("端口缺省应回退 %d: %q", config.DefaultPort, u)
		}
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
