package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseRequireLine(t *testing.T) {
	cases := []struct {
		name       string
		line       string
		wantOK     bool
		wantModule string
		wantIndir  bool
		wantDated  bool
	}{
		{
			name:       "pseudo_version_has_date",
			line:       "github.com/xdg-go/stringprep v1.0.4",
			wantOK:     true,
			wantModule: "github.com/xdg-go/stringprep",
		},
		{
			name:       "pseudo_version",
			line:       "golang.org/x/exp v0.0.0-20260908205506-85c1c2202aba",
			wantOK:     true,
			wantModule: "golang.org/x/exp",
			wantDated:  true,
		},
		{
			name:       "indirect",
			line:       "golang.org/x/exp v0.0.0-20260908205506-85c1c2202aba // indirect",
			wantOK:     true,
			wantModule: "golang.org/x/exp",
			wantIndir:  true,
			wantDated:  true,
		},
		{
			name:   "garbage",
			line:   "this is not a require line",
			wantOK: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, ok := parseRequireLine(c.line)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v", ok, c.wantOK)
			}
			if !ok {
				return
			}
			if strings.Compare(d.module, c.wantModule) != 0 {
				t.Fatalf("module = %q, want %q", d.module, c.wantModule)
			}
			if d.indirect != c.wantIndir {
				t.Fatalf("indirect = %v, want %v", d.indirect, c.wantIndir)
			}
			if d.commitTime.IsZero() == c.wantDated {
				t.Fatalf("commitTime zero = %v, wantDated = %v", d.commitTime.IsZero(), c.wantDated)
			}
		})
	}
}

func TestParseGoMod(t *testing.T) {
	dir := t.TempDir()
	body := `module example.com/x

go 1.26

require (
	github.com/a/b v1.2.3
	golang.org/x/exp v0.0.0-20260908205506-85c1c2202aba // indirect
)

require github.com/c/d v2.0.0+incompatible
`
	p := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	deps, err := parseGoMod(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 3 {
		t.Fatalf("got %d deps, want 3: %+v", len(deps), deps)
	}
	if !deps[1].indirect {
		t.Fatalf("deps[1] 应为 indirect: %+v", deps[1])
	}
	if deps[1].commitTime.IsZero() {
		t.Fatalf("伪版本应解析出日期: %+v", deps[1])
	}
	want := time.Date(2026, 9, 8, 20, 55, 6, 0, time.UTC)
	if !deps[1].commitTime.Equal(want) {
		t.Fatalf("commitTime = %v, want %v", deps[1].commitTime, want)
	}
}
