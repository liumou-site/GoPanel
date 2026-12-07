package service

import (
	"go/build"
	"testing"
)

func TestPkgFilesDiag(t *testing.T) {
	p, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("DIAG import dir: %v", err)
	}
	t.Fatalf("DIAG GoFiles=%d CgoFiles=%d IgnoredGoFiles=%d InvalidGoFiles=%d", len(p.GoFiles), len(p.CgoFiles), len(p.IgnoredGoFiles), len(p.InvalidGoFiles))
}
