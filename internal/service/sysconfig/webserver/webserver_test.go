package webserver

// webserver_test.go 落盘目标键解析的纯逻辑单测。

import "testing"

func TestParseKey(t *testing.T) {
	cases := []struct {
		key       string
		kind      string
		runMode   string
		container string
	}{
		{`nginx@native`, `nginx`, `native`, ``},
		{`openresty@docker:openresty`, `openresty`, `docker`, `openresty`},
		{`caddy@docker:my-caddy`, `caddy`, `docker`, `my-caddy`},
		{`nginx`, `nginx`, ``, ``},
	}
	for _, c := range cases {
		kind, runMode, container := ParseKey(c.key)
		if kind != c.kind || runMode != c.runMode || container != c.container {
			t.Errorf("ParseKey(%q) = (%q,%q,%q)，期望 (%q,%q,%q)",
				c.key, kind, runMode, container, c.kind, c.runMode, c.container)
		}
	}
}

func TestTargetKeyRoundTrip(t *testing.T) {
	native := &Target{Kind: KindNginx, RunMode: `native`}
	if native.TargetKey() != `nginx@native` {
		t.Fatalf("native TargetKey = %q", native.TargetKey())
	}
	docker := &Target{Kind: KindOpenResty, RunMode: `docker`, Container: `openresty`}
	if docker.TargetKey() != `openresty@docker:openresty` {
		t.Fatalf("docker TargetKey = %q", docker.TargetKey())
	}
}
