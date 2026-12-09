package configsync

import (
	"strings"
	"testing"
)

// 配置同步：格式探测、nginx/caddy 配置解析为站点模型、端口与负载均衡策略纯函数。

func TestDetectConfigFormat(t *testing.T) {
	cases := []struct {
		content string
		want    ConfigFormat
	}{
		{"server { listen 80; server_name a.com; }", FormatNginx},
		{"# comment\nserver {\n\tlisten 443 ssl;\n}", FormatNginx},
		{"a.com {\n\treverse_proxy 127.0.0.1:8080\n}", FormatCaddy2},
		{"http://a.com {\n\tproxy / 127.0.0.1:8080\n}", FormatCaddy1},
		{"random text without directives", FormatCaddy2}, // 无法识别时默认 caddy2
		{"", FormatCaddy2},
	}
	for _, c := range cases {
		if got := DetectConfigFormat(c.content); strings.Compare(string(got), string(c.want)) != 0 {
			t.Errorf("DetectConfigFormat(%q) = %v, 期望 %v", c.content, got, c.want)
		}
	}
}

func TestParseNginxfile(t *testing.T) {
	content := `
upstream backend {
	server 10.0.0.1:8080 weight=1;
	server 10.0.0.2:8080;
}
server {
	listen 80;
	server_name www.a.com a.com;
	location / {
		proxy_pass http://backend;
	}
}
`
	sites, err := ParseConfig(FormatNginx, content)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	// server_name 含 2 个域名，按域名拆分生成 2 个站点
	if len(sites) != 2 {
		t.Fatalf("应解析 2 个站点（多域名拆分），实际 %d", len(sites))
	}
	s := sites[0]
	if strings.Compare(s.Domain, "www.a.com") != 0 {
		t.Fatalf("域名错误: %q", s.Domain)
	}
	if strings.Compare(s.Listen, "80") != 0 {
		t.Fatalf("监听端口错误: %q", s.Listen)
	}
	if len(s.Upstream) != 2 || strings.Compare(s.Upstream[0], "10.0.0.1:8080") != 0 {
		t.Fatalf("上游节点错误: %v", s.Upstream)
	}
	if strings.Compare(sites[1].Domain, "a.com") != 0 {
		t.Fatalf("第二域名站点错误: %q", sites[1].Domain)
	}
}

func TestParseCaddyfile(t *testing.T) {
	content := `
a.example.com {
	reverse_proxy 127.0.0.1:9001
}
b.example.com {
	handle_path /api/* {
		reverse_proxy 127.0.0.1:9002
	}
}
`
	sites, err := ParseConfig(FormatCaddy2, content)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sites) != 2 {
		t.Fatalf("应解析 2 个站点，实际 %d", len(sites))
	}
	if strings.Compare(sites[0].Domain, "a.example.com") != 0 {
		t.Fatalf("首个站点域名错误: %q", sites[0].Domain)
	}
	if strings.Compare(sites[0].Listen, "443") != 0 {
		t.Fatalf("caddy 默认监听应为 443，实际 %q", sites[0].Listen)
	}
}

func TestParseCaddyfileV1(t *testing.T) {
	content := `
http://a.example.com {
	proxy / 127.0.0.1:9001
}
`
	sites, err := ParseConfig(FormatCaddy1, content)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sites) != 1 || strings.Compare(sites[0].Domain, "a.example.com") != 0 {
		t.Fatalf("Caddy v1 解析错误: %+v", sites)
	}
}

func TestListenPortOf(t *testing.T) {
	cases := map[string]int{
		"80":           80,
		"443":          443,
		"8080":         8080,
		"[::]:80":      80,
		"0.0.0.0:3000": 3000,
		"":             0,
		"443 ssl":      0, // 含附加参数无法解析端口
		"not-a-port":   0,
	}
	for in, want := range cases {
		if got := listenPortOf(in); got != want {
			t.Errorf("listenPortOf(%q) = %d, 期望 %d", in, got, want)
		}
	}
}

func TestCaddyLoadBalancePolicy(t *testing.T) {
	// 返回 Caddyfile 片段（lb_policy 指令块），不支持的策略返回空串
	if got := caddyLoadBalancePolicy("random"); !strings.Contains(got, "lb_policy random") {
		t.Fatalf("random 策略应生成 lb_policy 片段: %q", got)
	}
	if got := caddyLoadBalancePolicy("ip_hash"); !strings.Contains(got, "lb_policy ip_hash") {
		t.Fatalf("ip_hash 策略应生成片段: %q", got)
	}
	if got := caddyLoadBalancePolicy("unknown"); strings.Compare(got, "") != 0 {
		t.Fatalf("未知策略应返回空串: %q", got)
	}
}
