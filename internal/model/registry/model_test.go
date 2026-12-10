package registry

import (
	"strings"
	"testing"
)

func TestProtocolValid(t *testing.T) {
	for _, v := range []Protocol{ProtocolHTTPS, ProtocolHTTP} {
		if !v.Valid() {
			t.Errorf("Protocol(%q).Valid() 应为 true", v)
		}
	}
	for _, v := range []Protocol{"", "HTTPS", "ftp", " https "} {
		if v.Valid() {
			t.Errorf("Protocol(%q).Valid() 应为 false（严格匹配）", v)
		}
	}
}

func TestRegistryTableName(t *testing.T) {
	if got := (Registry{}).TableName(); strings.Compare(got, "docker_registry") != 0 {
		t.Fatalf("TableName = %q", got)
	}
}
