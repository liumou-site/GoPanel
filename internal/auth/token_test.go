// token_test.go 令牌管理器单元测试。
package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTokenIssueResolve(t *testing.T) {
	m := NewTokenManager(time.Hour)
	token := m.Issue(`admin`)
	if strings.Compare(token, ``) == 0 {
		t.Fatalf("issue returned empty token")
	}
	if got := m.Resolve(token); strings.Compare(got, `admin`) != 0 {
		t.Fatalf("resolve = %q, want admin", got)
	}
	// 未知令牌
	if got := m.Resolve(`deadbeef`); strings.Compare(got, ``) != 0 {
		t.Fatalf("resolve unknown = %q, want empty", got)
	}
	// 空令牌
	if got := m.Resolve(``); strings.Compare(got, ``) != 0 {
		t.Fatalf("resolve empty = %q, want empty", got)
	}
}

func TestTokenRevoke(t *testing.T) {
	m := NewTokenManager(time.Hour)
	token := m.Issue(`admin`)
	m.Revoke(token)
	if got := m.Resolve(token); strings.Compare(got, ``) != 0 {
		t.Fatalf("resolve after revoke = %q, want empty", got)
	}
	// 重复吊销不 panic
	m.Revoke(token)
}

func TestTokenExpiry(t *testing.T) {
	m := NewTokenManager(10 * time.Millisecond)
	token := m.Issue(`admin`)
	time.Sleep(30 * time.Millisecond)
	if got := m.Resolve(token); strings.Compare(got, ``) != 0 {
		t.Fatalf("resolve expired = %q, want empty", got)
	}
}

func TestTokenDefaultTTL(t *testing.T) {
	if NewTokenManager(0).ttl != DefaultTokenTTL {
		t.Fatalf("default ttl not applied")
	}
}
