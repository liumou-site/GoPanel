package app

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/netaddr"
	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
)

// ---------- 站点地址前缀 ----------

const loopbackBase = "http://127.0.0.1:18080"

// 显式站点地址（-se=URL / GOPANEL_BASE_URL）：只给这一条，网卡 IP 一律不参与
func TestResolveBaseURLsExplicit(t *testing.T) {
	t.Setenv(envBaseURL, "")
	got := resolveBaseURLs(&config.Config{}, "https://panel.example.com")
	if len(got) != 1 || strings.Compare(got[0], "https://panel.example.com") != 0 {
		t.Fatalf("显式站点地址应单条返回: %v", got)
	}
	got = resolveBaseURLs(&config.Config{}, "panel.example.com:8443")
	if len(got) != 1 || strings.Compare(got[0], "http://panel.example.com:8443") != 0 {
		t.Fatalf("缺协议应补 http://: %v", got)
	}
	got = resolveBaseURLs(&config.Config{}, "https://panel.example.com/")
	if len(got) != 1 || strings.Compare(got[0], "https://panel.example.com") != 0 {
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
	if strings.Compare(got[len(got)-1], loopbackBase) != 0 {
		// 回环由 netaddr.Hosts() 排在网卡之后，主机名推断的地址再垫最后一层
		hostname, _ := os.Hostname()
		if want := netaddr.HostBaseURL(hostname, 18080); strings.Compare(got[len(got)-1], want) != 0 {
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

// 开启 HTTPS 直出（[server] tls_enable）时，未显式传站点地址的入口一律用 https://：
// 协议头写死 http 会给出一条直连不进去的地址（ISSUE #186）
func TestResolveBaseURLsHTTPS(t *testing.T) {
	t.Setenv(envBaseURL, "")
	cfg := &config.Config{Server: config.Server{Port: 18080, TLSEnable: true}}
	got := resolveBaseURLs(cfg, "")
	if len(got) < 2 {
		t.Fatalf("至少应给出回环与主机名两条入口: %v", got)
	}
	for _, u := range got {
		if !strings.HasPrefix(u, "https://") || !strings.HasSuffix(u, ":18080") {
			t.Fatalf("开启 TLS 后入口应为 https:// 前缀: %q（全部: %v）", u, got)
		}
	}
	// 显式站点地址原样透传，不被 tls_enable 改写（反代可能是 http 或 https）
	if got := resolveBaseURLs(cfg, "http://panel.example.com"); len(got) != 1 || strings.Compare(got[0], "http://panel.example.com") != 0 {
		t.Fatalf("显式站点地址不应被改写: %v", got)
	}
}

// 入口地址段本身不受协议影响，https 前缀照样拼出完整登录地址
func TestPrintEntryEnabledHTTPS(t *testing.T) {
	var buf bytes.Buffer
	printEntry(&buf, safesvc.SafeEntryInfo{Enabled: true, Path: "x7k2m9qd", LoginURL: "/x7k2m9qd/login"},
		[]string{"https://192.168.0.1:12395", "https://127.0.0.1:12395"})
	out := buf.String()
	for _, want := range []string{
		"登录地址: https://192.168.0.1:12395/#/x7k2m9qd/login",
		"  https://127.0.0.1:12395/#/x7k2m9qd/login",
		"相对路径: #/x7k2m9qd/login",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少 %q\n实际内容: %s", want, out)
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
		if got := withScheme(in); strings.Compare(got, want) != 0 {
			t.Errorf("withScheme(%q) = %q, want %q", in, got, want)
		}
	}
}
