package container

import "testing"

func TestIsPredefineNetwork(t *testing.T) {
	cases := []struct {
		desc    string
		name    string
		ingress bool
		scope   string
		want    bool
	}{
		{"bridge 为内置网络", "bridge", false, "local", true},
		{"host 为内置网络", "host", false, "local", true},
		{"none 为内置网络", "none", false, "local", true},
		{"内置网络名大小写不敏感", "Bridge", false, "local", true},
		{"ingress 网络不可清理", "ingress", true, "swarm", true},
		{"swarm 范围网络不可清理", "overlay-net", false, "swarm", true},
		{"自定义 bridge 网络可清理", "gopanel-net", false, "local", false},
		{"名称含 bridge 的自定义网络可清理", "my-bridge-net", false, "local", false},
	}
	for _, c := range cases {
		if got := isPredefineNetwork(c.name, c.ingress, c.scope); got != c.want {
			t.Errorf(`%s：isPredefineNetwork(%q, %v, %q) = %v，期望 %v`,
				c.desc, c.name, c.ingress, c.scope, got, c.want)
		}
	}
}
