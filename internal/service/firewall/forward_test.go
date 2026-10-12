package firewall

import (
	"testing"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

func TestForwardCommentRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		opt    *firewalldata.PortForwardOption
		local  bool
		token  string
		remark string
	}{
		{
			name: "remote with remark", local: false,
			opt:   &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "8080", DstIP: "192.168.1.10", DstPort: "80", Remark: "my web"},
			token: "tcp-8080-192.168.1.10-80", remark: "my web",
		},
		{
			name: "local no remark", local: true,
			opt:   &firewalldata.PortForwardOption{Protocol: "udp", SrcPort: "53", DstPort: "5353"},
			token: "udp-53-local-5353", remark: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			comment := forwardComment(c.opt, c.local)
			token, remark := parseForwardComment(comment)
			if token != c.token || remark != c.remark {
				t.Fatalf("got (%q,%q), want (%q,%q)", token, remark, c.token, c.remark)
			}
		})
	}
}

func TestValidateForwardOption(t *testing.T) {
	cases := []struct {
		name string
		opt  *firewalldata.PortForwardOption
		want bool
	}{
		{"remote ok", &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "8080", DstIP: "10.0.0.5", DstPort: "80"}, true},
		{"local ok", &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "8080", DstPort: "9090"}, true},
		{"bad proto", &firewalldata.PortForwardOption{Protocol: "icmp", SrcPort: "8080", DstPort: "80"}, false},
		{"src range", &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "80-81", DstPort: "80"}, false},
		{"dst too large", &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "8080", DstPort: "70000"}, false},
		{"dst cidr", &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "8080", DstIP: "10.0.0.0/8", DstPort: "80"}, false},
		{"bad iface", &firewalldata.PortForwardOption{Protocol: "tcp", SrcPort: "8080", DstPort: "80", InIface: "et h0"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateForwardOption(c.opt)
			if (err == nil) != c.want {
				t.Fatalf("got err=%v, want valid=%v", err, c.want)
			}
		})
	}
}

func TestParseFwdIptLine(t *testing.T) {
	remote := `-A GOPANEL_FWD -i eth0 -p tcp -m tcp --dport 8080 -m comment --comment gpfwd:tcp-8080-192.168.1.10-80|my web -j DNAT --to-destination 192.168.1.10:80`
	f := parseFwdIptLine(remote)
	if f == nil || f.Local || f.Protocol != "tcp" || f.SrcPort != "8080" ||
		f.InIface != "eth0" || f.DstIP != "192.168.1.10" || f.DstPort != "80" || f.Remark != "my web" {
		t.Fatalf("remote parse wrong: %+v", f)
	}
	local := `-A GOPANEL_FWD -p tcp -m tcp --dport 9090 -m comment --comment gpfwd:tcp-9090-local-9091 -j REDIRECT --to-ports 9091`
	l := parseFwdIptLine(local)
	if l == nil || !l.Local || l.DstPort != "9091" || l.DstIP != "127.0.0.1" {
		t.Fatalf("local parse wrong: %+v", l)
	}
	if parseFwdIptLine(`-P PREROUTING ACCEPT`) != nil {
		t.Fatal("non-forward line should be ignored")
	}
}

func TestParseFwdIptLineQuotedComment(t *testing.T) {
	// 真实 iptables -S 输出：comment 一律用双引号包裹（含空格备注），
	// 引号不应吞掉备注，也不应影响规则主体解析。
	remote := `-A GOPANEL_FWD -p tcp -m tcp --dport 8080 -m comment --comment "gpfwd:tcp-8080-192.168.1.10-80|my web" -j DNAT --to-destination 192.168.1.10:80`
	f := parseFwdIptLine(remote)
	if f == nil || f.Local || f.Protocol != "tcp" || f.SrcPort != "8080" ||
		f.DstIP != "192.168.1.10" || f.DstPort != "80" || f.Remark != "my web" {
		t.Fatalf("quoted-comment remote parse wrong: %+v", f)
	}
	local := `-A GOPANEL_FWD -p tcp -m tcp --dport 9090 -m comment --comment "gpfwd:tcp-9090-local-9091" -j REDIRECT --to-ports 9091`
	l := parseFwdIptLine(local)
	if l == nil || !l.Local || l.DstPort != "9091" || l.DstIP != "127.0.0.1" {
		t.Fatalf("quoted-comment local parse wrong: %+v", l)
	}
	// 链声明行（-S 可能带 -N）与无关行应被忽略
	if parseFwdIptLine(`-N GOPANEL_FWD`) != nil {
		t.Fatal("-N 声明行应被忽略")
	}
}

func TestParseFwdNftLine(t *testing.T) {
	remote := `iifname "eth0" tcp dport 8080 dnat to 192.168.1.10:80 comment "gpfwd:tcp-8080-192.168.1.10-80|my web" # handle 5`
	f := parseFwdNftLine(remote)
	if f == nil || f.Local || f.InIface != "eth0" || f.DstIP != "192.168.1.10" ||
		f.DstPort != "80" || f.Remark != "my web" || f.ID != "nftables|5" {
		t.Fatalf("remote parse wrong: %+v", f)
	}
	local := `tcp dport 9090 redirect to 9091 comment "gpfwd:tcp-9090-local-9091" # handle 6`
	l := parseFwdNftLine(local)
	if l == nil || !l.Local || l.DstPort != "9091" {
		t.Fatalf("local parse wrong: %+v", l)
	}
}
