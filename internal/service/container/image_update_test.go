package container

import (
	"strings"
	"testing"
)

// TestPickUpdateTag 首个非 <none> 标签；全为 <none> 或空时返回空串
func TestPickUpdateTag(t *testing.T) {
	cases := []struct {
		tags []string
		want string
	}{
		{[]string{`nginx:1.27`, `nginx:latest`}, `nginx:1.27`},
		{[]string{`<none>:<none>`, `redis:7`}, `redis:7`},
		{[]string{`<none>:<none>`}, ``},
		{nil, ``},
	}
	for _, c := range cases {
		if got := pickUpdateTag(c.tags); strings.Compare(got, c.want) != 0 {
			t.Errorf(`pickUpdateTag(%v) = %q, want %q`, c.tags, got, c.want)
		}
	}
}

// TestSplitRepoDigest 从「repo@sha256:…」取摘要；无 @ 或非 sha256 时报不适用
func TestSplitRepoDigest(t *testing.T) {
	if d, ok := splitRepoDigest(`nginx@sha256:abc123`); !ok || strings.Compare(d, `sha256:abc123`) != 0 {
		t.Errorf(`splitRepoDigest nginx = %q %v`, d, ok)
	}
	if _, ok := splitRepoDigest(`nginx`); ok {
		t.Error(`无 @ 的 RepoDigest 应不可解析`)
	}
	if _, ok := splitRepoDigest(`nginx@md5:abc`); ok {
		t.Error(`非 sha256 摘要应不可解析`)
	}
}

// TestShortImageID 镜像 ID 缩写：去 sha256: 前缀并截断 12 位
func TestShortImageID(t *testing.T) {
	full := `sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`
	if got := shortImageID(full); strings.Compare(got, `0123456789ab`) != 0 {
		t.Errorf(`shortImageID(full) = %q`, got)
	}
	if got := shortImageID(`0123456789ab`); strings.Compare(got, `0123456789ab`) != 0 {
		t.Errorf(`shortImageID(short) = %q`, got)
	}
	if strings.Compare(shortImageID(``), ``) != 0 {
		t.Error(`空 ID 应返回空串`)
	}
}
