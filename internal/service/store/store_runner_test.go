package service

import "testing"

func TestNormalizeImageKey(t *testing.T) {
	cases := map[string]string{
		" docker.io/library/nginx:latest ":           "nginx:latest",
		"registry.example.com/app/api:v2@sha256:abc": "registry.example.com/app/api:v2",
		"docker.io/redis:7":                          "redis:7",
	}
	for input, want := range cases {
		if got := normalizeImageKey(input); got != want {
			t.Fatalf("normalizeImageKey(%q) = %q, want %q", input, got, want)
		}
	}
}
