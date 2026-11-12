package hostnode

import "testing"

func TestHostNodeApplyDefaults(t *testing.T) {
	cases := []struct {
		name    string
		in      HostNode
		wantSt  string
		wantURL string
	}{
		{"空值", HostNode{}, StatusUnknown, ""},
		{"裸主机名补 http", HostNode{Address: "10.0.0.1:8080"}, StatusUnknown, "http://10.0.0.1:8080"},
		{"已有 http 不重复补", HostNode{Address: "http://a.com"}, StatusUnknown, "http://a.com"},
		{"已有 https 不重复补", HostNode{Address: "https://a.com"}, StatusUnknown, "https://a.com"},
		{"已有状态不被覆盖", HostNode{Address: "a.com", Status: "online"}, "online", "http://a.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.in
			m.ApplyDefaults()
			if m.Status != tc.wantSt || m.Address != tc.wantURL {
				t.Fatalf("结果 = %+v，期望 status=%q address=%q", m, tc.wantSt, tc.wantURL)
			}
		})
	}
}

func TestStringsHasPrefix(t *testing.T) {
	if !stringsHasPrefix("https://x", "http://", "https://") {
		t.Error("应命中第二个前缀")
	}
	if stringsHasPrefix("ftp://x", "http://", "https://") {
		t.Error("无匹配应返回 false")
	}
	if stringsHasPrefix("http", "http://") {
		t.Error("短于前缀不应命中")
	}
}

func TestHostNodeTableName(t *testing.T) {
	if got := (HostNode{}).TableName(); got != "host_node" {
		t.Fatalf("TableName = %q", got)
	}
}
