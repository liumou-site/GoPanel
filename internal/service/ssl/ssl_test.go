package ssl

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// 证书托管：ACME 域名输入校验与 CA 目录布局（纯逻辑，不发起网络请求）。

func TestRejectNonDomainInputs(t *testing.T) {
	if err := rejectNonDomainInputs([]string{"a.example.com", "b.example.com"}); err != nil {
		t.Fatalf("合法域名不应报错: %v", err)
	}
	if err := rejectNonDomainInputs([]string{"*.example.com"}); err != nil {
		t.Fatalf("通配符域名不应报错: %v", err)
	}
	if err := rejectNonDomainInputs([]string{"1.2.3.4"}); !errors.Is(err, ErrInvalidDomainsForACME) {
		t.Fatalf("IP 应被拒绝为 ACME 域名: %v", err)
	}
	if err := rejectNonDomainInputs([]string{"a.example.com", "10.0.0.1"}); !errors.Is(err, ErrInvalidDomainsForACME) {
		t.Fatalf("混合 IP 应整体拒绝: %v", err)
	}
}

func TestCADirectoryLayout(t *testing.T) {
	dir := CADir()
	if strings.Compare(dir, "") == 0 {
		t.Fatal("CA 目录不应为空")
	}
	if strings.Compare(filepath.Dir(CAPath()), dir) != 0 {
		t.Fatalf("CA 证书应在 CA 目录下: %s %s", CAPath(), dir)
	}
}
