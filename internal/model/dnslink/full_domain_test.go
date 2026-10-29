package dnslink

import "testing"

func TestFullDomainOf(t *testing.T) {
	cases := []struct {
		name   string
		host   string
		domain string
		want   string
	}{
		{"根记录", `@`, `example.com`, `example.com`},
		{"空主机记录", ``, `example.com`, `example.com`},
		{"一级子域", `www`, `example.com`, `www.example.com`},
		{"多级子域", `a.b`, `example.com`, `a.b.example.com`},
		{"已含域名后缀", `www.example.com`, `example.com`, `www.example.com`},
		{"等于域名", `example.com`, `example.com`, `example.com`},
		{"域名大小写与尾点归一", `WWW`, `Example.COM.`, `www.example.com`},
		{"主机记录带尾点", `www.`, `example.com`, `www.example.com`},
		{"域名为空", `www`, ``, ``},
	}
	for _, c := range cases {
		if got := FullDomainOf(c.host, c.domain); got != c.want {
			t.Fatalf("%s: FullDomainOf(%q, %q) = %q, want %q", c.name, c.host, c.domain, got, c.want)
		}
	}
}
