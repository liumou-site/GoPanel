package proxy

import (
	"strings"
	"testing"
)

func TestValidSiteType(t *testing.T) {
	for _, v := range []string{SiteTypeReverse, SiteTypeStatic, SiteTypeSub, SiteTypeTCP} {
		if !ValidSiteType(v) {
			t.Errorf("ValidSiteType(%q) 应为 true", v)
		}
	}
	for _, v := range []string{"", "REVERSE", "unknown"} {
		if ValidSiteType(v) {
			t.Errorf("ValidSiteType(%q) 应为 false（严格匹配）", v)
		}
	}
}

func TestPathPrefix(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "/"},
		{"   ", "/"},
		{"api", "/api"},
		{" /api ", "/api"},
		{"/already", "/already"},
	}
	for _, tc := range cases {
		m := &ReverseProxy{Path: tc.in}
		if got := m.PathPrefix(); strings.Compare(got, tc.want) != 0 {
			t.Errorf("PathPrefix(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestDomainKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "*"},
		{" , ; ", "*"},
		{"B.com, a.com", "a.com,b.com"},
		{"a.com A.com a.com.", "a.com"},
		{"  Example.COM.  ", "example.com"},
	}
	for _, tc := range cases {
		m := &ReverseProxy{Domain: tc.in}
		if got := m.DomainKey(); strings.Compare(got, tc.want) != 0 {
			t.Errorf("DomainKey(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestDisplayDomain(t *testing.T) {
	cases := []struct {
		name   string
		domain string
		port   int
		want   string
	}{
		{"无域名无端口", "", 0, "localhost"},
		{"无域名有端口", "", 8080, ":8080"},
		{"默认端口 80 不带端口", "a.com", 80, "a.com"},
		{"默认端口 443 不带端口", "a.com", 443, "a.com"},
		{"非默认端口补端口", "a.com", 8080, "a.com:8080"},
		{"已带显式端口不重复补", "a.com:9000", 8080, "a.com:9000"},
		{"IPv6 带端口不重复补", "[::1]:9000", 8080, "[::1]:9000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &ReverseProxy{Domain: tc.domain, ListenPort: tc.port}
			if got := m.DisplayDomain(); strings.Compare(got, tc.want) != 0 {
				t.Fatalf("DisplayDomain() = %q，期望 %q", got, tc.want)
			}
		})
	}
}

func TestProxyEndpointKey(t *testing.T) {
	m := &ReverseProxy{Domain: "B.com, a.com", ListenPort: 8080, Path: "api"}
	if got := m.ProxyEndpointKey(); strings.Compare(got, "a.com,b.com|8080|/api") != 0 {
		t.Fatalf("ProxyEndpointKey() = %q", got)
	}
}

func TestApplyDefaults(t *testing.T) {
	m := &ReverseProxy{Path: "api"}
	m.ApplyDefaults()
	if strings.Compare(m.Path, "/api") != 0 || strings.Compare(m.Type, SiteTypeReverse) != 0 || strings.Compare(m.Protocol, "http") != 0 ||
		strings.Compare(m.LoadBalance, "round_robin") != 0 || strings.Compare(m.SslEnabled, "off") != 0 || strings.Compare(m.Status, "enabled") != 0 || strings.Compare(m.AuthEnabled, "off") != 0 {
		t.Fatalf("ApplyDefaults() = %+v", m)
	}

	tcp := &ReverseProxy{Type: SiteTypeTCP, AuthEnabled: "on", AuthRealm: "  "}
	tcp.ApplyDefaults()
	if strings.Compare(tcp.ProxyProtocol, "tcp") != 0 {
		t.Fatalf("tcp_udp 类型应默认 ProxyProtocol=tcp，实际 %q", tcp.ProxyProtocol)
	}
	if strings.Compare(tcp.AuthRealm, "Authorized") != 0 {
		t.Fatalf("开启认证且 realm 为空应回落 Authorized，实际 %q", tcp.AuthRealm)
	}
}
