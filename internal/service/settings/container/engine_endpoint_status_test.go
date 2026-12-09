package container

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEndpointRestriction(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		endpoint string
		want     bool
	}{
		{"linux 用户态 kiri 受限", `kiri`, `unix:///run/user/1004/kiri/docker.sock`, true},
		{"用户家目录 kiri 受限", `kiri`, `unix:///home/testuser/.kiri/run/docker.sock`, true},
		{"rootless podman 不受限", `podman`, `unix:///run/user/1004/podman/podman.sock`, false},
		{"系统级 kiri 不受限", `kiri`, `unix:///run/kiri/docker.sock`, false},
		{"docker 不受限", `docker`, `unix:///var/run/docker.sock`, false},
		{"tcp 端点不套本地规则", `kiri`, `tcp://127.0.0.1:2375`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EndpointRestriction(tt.kind, tt.endpoint)
			if (strings.Compare(got, ``) != 0) != tt.want {
				t.Fatalf(`EndpointRestriction(%q,%q)=%q，期望受限=%v`, tt.kind, tt.endpoint, got, tt.want)
			}
			if tt.want && !strings.Contains(got, `Kiri`) {
				t.Fatalf(`受限原因缺少 Kiri 说明：%q`, got)
			}
		})
	}
}

func TestRuntimeEndpointIssueMissingSocket(t *testing.T) {
	missing := `unix://` + filepath.Join(t.TempDir(), `no-such.sock`)
	issue := RuntimeEndpointIssue(missing, ``)
	if !strings.Contains(issue, `不存在`) {
		t.Fatalf(`缺失 socket 应返回不存在，实际 %q`, issue)
	}
}

func TestRuntimeEndpointIssueKiriBeforeSocketChecks(t *testing.T) {
	// 即使 socket 不存在，用户态 Kiri 也应先返回受限原因，避免把“受限”
	// 误报成“文件不存在”。
	issue := RuntimeEndpointIssue(`unix:///run/user/1004/kiri/docker.sock`, ``)
	if !strings.Contains(issue, `Kiri`) {
		t.Fatalf(`用户态 Kiri 应优先返回受限原因，实际 %q`, issue)
	}
}
