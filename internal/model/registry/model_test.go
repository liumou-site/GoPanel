package registry

import "testing"

func TestValidProtocol(t *testing.T) {
	for _, v := range []string{ProtocolHTTPS, ProtocolHTTP} {
		if !ValidProtocol(v) {
			t.Errorf("ValidProtocol(%q) 应为 true", v)
		}
	}
	for _, v := range []string{"", "HTTPS", "ftp", " https "} {
		if ValidProtocol(v) {
			t.Errorf("ValidProtocol(%q) 应为 false（严格匹配）", v)
		}
	}
}

func TestRegistryTableName(t *testing.T) {
	if got := (Registry{}).TableName(); got != "docker_registry" {
		t.Fatalf("TableName = %q", got)
	}
}
