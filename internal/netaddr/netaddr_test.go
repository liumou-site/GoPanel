package netaddr

import (
	"net"
	"strings"
	"testing"
)

// ---------- 地址拼接 ----------

func TestFormat(t *testing.T) {
	cases := []struct {
		name string
		ip   string
		port int
		want string
	}{
		{"常规", "192.168.1.10", 12395, "http://192.168.1.10:12395"},
		{"自定义端口", "10.0.0.2", 8080, "http://10.0.0.2:8080"},
		{"端口缺省回退默认值", "10.0.0.2", 0, "http://10.0.0.2:12395"},
		{"端口越界回退默认值", "10.0.0.2", 70000, "http://10.0.0.2:12395"},
		{"IPv6 加方括号", "::1", 12395, "http://[::1]:12395"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Format(c.ip, c.port); strings.Compare(got, c.want) != 0 {
				t.Fatalf("Format(%q, %d) = %q, want %q", c.ip, c.port, got, c.want)
			}
		})
	}
}

// ---------- 主机名站点前缀 ----------

// 主机名可用时按 host:port 拼；为空 / 端口非法时逐级回退，保证前缀始终可拼接
func TestHostBaseURL(t *testing.T) {
	cases := []struct {
		name string
		host string
		port int
		want string
	}{
		{"常规", "panel.local", 8443, "http://panel.local:8443"},
		{"空主机名回退回环", "  ", 18080, "http://127.0.0.1:18080"},
		{"端口非法回退默认值", "panel.local", 0, "http://panel.local:12395"},
		{"端口越界回退默认值", "panel.local", 70000, "http://panel.local:12395"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HostBaseURL(c.host, c.port); strings.Compare(got, c.want) != 0 {
				t.Fatalf("HostBaseURL(%q, %d) = %q, want %q", c.host, c.port, got, c.want)
			}
		})
	}
}

// 协议头由调用方指定：面板直出 TLS 时主机名前缀必须是 https://
func TestHostBaseURLProto(t *testing.T) {
	cases := []struct {
		name  string
		host  string
		port  int
		https bool
		want  string
	}{
		{"http", "panel.local", 18080, false, "http://panel.local:18080"},
		{"https", "panel.local", 18080, true, "https://panel.local:18080"},
		{"https 空主机名回退回环", "", 0, true, "https://127.0.0.1:12395"},
		{"https IPv6 加方括号", "::1", 12395, true, "https://[::1]:12395"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HostBaseURLProto(c.host, c.port, c.https); strings.Compare(got, c.want) != 0 {
				t.Fatalf("HostBaseURLProto(%q, %d, %v) = %q, want %q", c.host, c.port, c.https, got, c.want)
			}
		})
	}
}

// ---------- 访问地址列表 ----------

// 显式站点地址（域名 / 反代部署）直接返回，网卡 IP 一律不参与
func TestURLsExplicitSite(t *testing.T) {
	got := URLs("  https://panel.example.com/  ", 12395)
	if len(got) != 1 || strings.Compare(got[0], "https://panel.example.com/") != 0 {
		t.Fatalf("显式站点地址应原样单条返回: %v", got)
	}
}

// 无站点地址时按本机网卡 IP 逐条拼接：全部带 http:// 与监听端口，
// 且必定包含回环地址（本机自测 / SSH 端口转发的兜底）
func TestURLsFromInterfaces(t *testing.T) {
	got := URLs("", 18080)
	if len(got) == 0 {
		t.Fatal("至少应给出一条访问地址")
	}
	for _, u := range got {
		if !strings.HasPrefix(u, "http://") || !strings.HasSuffix(u, ":18080") {
			t.Fatalf("地址格式不符: %q（全部: %v）", u, got)
		}
	}
	seen := map[string]bool{}
	for _, u := range got {
		if seen[u] {
			t.Fatalf("访问地址重复: %q（全部: %v）", u, got)
		}
		seen[u] = true
	}
	if !seen["http://127.0.0.1:18080"] {
		t.Fatalf("应包含回环地址: %v", got)
	}
}

// 端口缺省（配置未加载）时也应是完整可粘贴的地址
func TestURLsDefaultPort(t *testing.T) {
	for _, u := range URLs("", 0) {
		if !strings.HasSuffix(u, ":12395") {
			t.Fatalf("端口缺省应按默认端口拼接: %q", u)
		}
	}
}

// ---------- 网卡地址采集 ----------

// 回环地址固定排在末尾：SSH 端口转发 / 反代场景用户一眼能在列表底部找到
func TestHostsLoopbackLast(t *testing.T) {
	hosts := Hosts()
	if len(hosts) == 0 {
		t.Fatal("至少应返回回环地址")
	}
	if last := hosts[len(hosts)-1]; strings.Compare(last, loopback) != 0 {
		t.Fatalf("回环地址应排在末位，实际末位 %q（全部: %v）", last, hosts)
	}
	seen := map[string]bool{}
	for _, h := range hosts {
		if strings.Compare(h, "") == 0 || seen[h] {
			t.Fatalf("地址为空或重复: %q（全部: %v）", h, hosts)
		}
		seen[h] = true
	}
}

// ---------- IPv4 提取 ----------

func TestIPv4(t *testing.T) {
	cases := []struct {
		name string
		addr net.Addr
		want string
	}{
		{"IPv4 网段", &net.IPNet{IP: net.ParseIP("192.168.1.10"), Mask: net.CIDRMask(24, 32)}, "192.168.1.10"},
		{"IPv4 地址", &net.IPAddr{IP: net.ParseIP("10.0.0.2")}, "10.0.0.2"},
		{"IPv6 网段不参与", &net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)}, ""},
		{"未指定地址不参与", &net.IPNet{IP: net.IPv4zero, Mask: net.CIDRMask(0, 32)}, ""},
		{"其他地址类型", &net.UnixAddr{Name: "/tmp/x.sock", Net: "unix"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ipv4(c.addr); strings.Compare(got, c.want) != 0 {
				t.Fatalf("ipv4(%v) = %q, want %q", c.addr, got, c.want)
			}
		})
	}
}
