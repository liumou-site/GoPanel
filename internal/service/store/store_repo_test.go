package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestResolveStoreRemoteURL 远端仓库地址换算（cnb 目录页 / cnb 仓库根地址 / 静态直链）
func TestResolveStoreRemoteURL(t *testing.T) {
	cases := []struct {
		name   string
		base   string
		branch string
		rel    string
		want   string
	}{
		{
			name:   "cnb 目录页取索引文件",
			base:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/tree/master/index.toml",
			branch: "master",
			rel:    ``,
			want:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/git/raw/master/index.toml",
		},
		{
			name:   "cnb 目录页取应用文件",
			base:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/tree/master/index.toml",
			branch: "master",
			rel:    "apps/dbx.toml",
			want:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/git/raw/master/apps/dbx.toml",
		},
		{
			name:   "cnb 仓库根地址按分支换算索引文件",
			base:   "https://cnb.cool/liumou_site/Panel/PanelStore",
			branch: "master",
			rel:    ``,
			want:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/git/raw/master/index.toml",
		},
		{
			name:   "cnb 仓库根地址按分支换算应用文件",
			base:   "https://cnb.cool/liumou_site/Panel/PanelStore/index.toml",
			branch: "master",
			rel:    "apps/dbx.toml",
			want:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/git/raw/master/apps/dbx.toml",
		},
		{
			name:   "cnb 三级命名空间仓库根地址整条路径作仓库",
			base:   "https://cnb.cool/liumou_site/Panel/PanelStore/index.toml",
			branch: "master",
			rel:    "apps/dbx.toml",
			want:   "https://cnb.cool/liumou_site/Panel/PanelStore/-/git/raw/master/apps/dbx.toml",
		},
		{
			name:   "cnb 目录页子路径保留子路径",
			base:   "https://cnb.cool/owner/repo/-/tree/main/store/index.toml",
			branch: "main",
			rel:    "apps/dbx.toml",
			want:   "https://cnb.cool/owner/repo/-/git/raw/main/store/apps/dbx.toml",
		},
		{
			name:   "cnb 仓库根地址分支缺省取 main",
			base:   "https://cnb.cool/owner/repo",
			branch: ``,
			rel:    ``,
			want:   "https://cnb.cool/owner/repo/-/git/raw/main/index.toml",
		},
		{
			name:   "静态直链根目录取应用文件",
			base:   "https://example.com/store/index.toml",
			branch: "master",
			rel:    "apps/dbx.toml",
			want:   "https://example.com/store/apps/dbx.toml",
		},
		{
			name:   "静态直链取索引文件保持不变",
			base:   "https://example.com/store/index.toml",
			branch: "master",
			rel:    ``,
			want:   "https://example.com/store/index.toml",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := resolveStoreRemoteURL(c.base, c.branch, c.rel); strings.Compare(got, c.want) != 0 {
				t.Fatalf("地址换算不符:\n got %s\nwant %s", got, c.want)
			}
		})
	}
}

// TestOfficialStoreURLIndexable 官方商店地址可被仓库源正确换算为索引与应用地址
func TestOfficialStoreURLIndexable(t *testing.T) {
	repo := &storedata.Repo{URL: OfficialStoreURL, Branch: OfficialStoreBranch}
	repo.ApplyDefaults()

	if strings.Compare(repo.Branch, OfficialStoreBranch) != 0 {
		t.Fatalf("官方商店分支被默认值覆盖: %s", repo.Branch)
	}
	indexURL := repo.IndexURL()
	if strings.Compare(indexURL, OfficialStoreURL+`/index.toml`) != 0 {
		t.Fatalf("索引地址不符: %s", indexURL)
	}
	wantIndex := OfficialStoreURL + `/-/git/raw/` + OfficialStoreBranch + `/index.toml`
	if got := resolveStoreRemoteURL(indexURL, repo.Branch, ``); strings.Compare(got, wantIndex) != 0 {
		t.Fatalf("索引原始内容地址不符:\n got %s\nwant %s", got, wantIndex)
	}
	wantApp := OfficialStoreURL + `/-/git/raw/` + OfficialStoreBranch + `/apps/dbx.toml`
	if got := resolveStoreRemoteURL(indexURL, repo.Branch, `apps/dbx.toml`); strings.Compare(got, wantApp) != 0 {
		t.Fatalf("应用原始内容地址不符:\n got %s\nwant %s", got, wantApp)
	}
}
