package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

func TestStoreRepoCheckoutOf(t *testing.T) {
	cases := []struct {
		name       string
		url        string
		branch     string
		want       bool
		wantBranch string
		wantSubdir string
	}{
		{`cnb 仓库根`, `https://cnb.cool/a/b/PanelStore`, `master`, true, `master`, ``},
		{`cnb 目录页`, `https://cnb.cool/a/b/PanelStore/-/tree/dev/store`, ``, true, `dev`, `store`},
		{`cnb 索引直链`, `https://cnb.cool/a/b/PanelStore/-/git/raw/master/index.toml`, `master`, false, ``, ``},
		{`Release 附件`, `https://cnb.cool/a/b/PanelStore/-/releases/download/rolling/index.toml`, `master`, false, ``, ``},
		{`静态站点`, `https://example.com/store`, ``, false, ``, ``},
		{`GitHub 仓库根`, `https://github.com/o/r`, `main`, true, `main`, ``},
		{`目录页越界`, `https://cnb.cool/a/b/PanelStore/-/tree/master/../etc`, ``, false, ``, ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := storeRepoCheckoutOf(&storedata.Repo{URL: tc.url, Branch: tc.branch})
			if ok != tc.want {
				t.Fatalf(`checkout=%v, want %v`, ok, tc.want)
			}
			if !ok {
				return
			}
			if strings.Compare(got.Branch, tc.wantBranch) != 0 || strings.Compare(got.Subdir, tc.wantSubdir) != 0 {
				t.Fatalf(`branch=%q subdir=%q, want %q %q`, got.Branch, got.Subdir, tc.wantBranch, tc.wantSubdir)
			}
		})
	}
}

func TestCheckoutStoreRepoAndLoadIndex(t *testing.T) {
	src := t.TempDir()
	repo, err := git.PlainInit(src, false)
	if err != nil {
		t.Fatalf(`init repo: %v`, err)
	}
	if err := os.Mkdir(filepath.Join(src, `apps`), 0o755); err != nil {
		t.Fatalf(`mkdir apps: %v`, err)
	}
	indexData := []byte("schema = \"gopanel.store/v1\"\nkey = \"demo\"\n[[apps]]\nident = \"demo\"\nfile = \"apps/demo.toml\"\n")
	appData := []byte("schema = \"gopanel.store/v1\"\ntype = \"docker\"\nident = \"demo\"\nname = \"Demo\"\n")
	writeRepoFile(t, filepath.Join(src, `index.toml`), indexData)
	writeRepoFile(t, filepath.Join(src, `apps`, `demo.toml`), appData)
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf(`worktree: %v`, err)
	}
	if _, err := wt.Add(`.`); err != nil {
		t.Fatalf(`add: %v`, err)
	}
	if _, err := wt.Commit(`init`, &git.CommitOptions{Author: &object.Signature{
		Name: `test`, Email: `test@example.com`, When: time.Now(),
	}}); err != nil {
		t.Fatalf(`commit: %v`, err)
	}

	storedRepo := &storedata.Repo{Key: `demo`, URL: src, Branch: `master`}
	svc := &StoreService{}
	dir, err := svc.checkoutStoreRepo(context.Background(), storedata.CheckoutRepoParams{
		Repo:   storedRepo,
		Source: storedata.CheckoutSource{URL: src, Branch: `master`},
		Root:   t.TempDir(),
	})
	if err != nil {
		t.Fatalf(`checkout: %v`, err)
	}
	index, raw, err := svc.loadStoreIndexAt(context.Background(), storedRepo, dir)
	if err != nil {
		t.Fatalf(`load index: %v`, err)
	}
	if len(index.Apps) != 1 {
		t.Fatalf(`apps=%d, want 1`, len(index.Apps))
	}
	spec, err := svc.fetchStoreAppAt(context.Background(),
		storeAppLoad{repo: storedRepo, raw: raw, localRoot: dir}, index.Apps[0])
	if err != nil {
		t.Fatalf(`load app: %v`, err)
	}
	if strings.Compare(spec.Ident, `demo`) != 0 || strings.Compare(spec.Name, `Demo`) != 0 {
		t.Fatalf(`spec=%+v`, spec)
	}
}

func writeRepoFile(t *testing.T, file string, data []byte) {
	t.Helper()
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatalf(`write %s: %v`, file, err)
	}
}
